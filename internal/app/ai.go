package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"vshell/internal/models"
)

const (
	defaultAIBaseURL = "https://api.openai.com/v1"
	defaultAIModel   = "gpt-5-mini"
)

var aiRequestState = struct {
	sync.Mutex
	cancel map[string]context.CancelFunc
}{cancel: make(map[string]context.CancelFunc)}

func (a *AppService) GetAIConfig() (models.AIConfig, error) {
	config := models.AIConfig{BaseURL: defaultAIBaseURL, Model: defaultAIModel}
	rows, err := a.db.Query("SELECT key, value FROM app_settings WHERE key IN ('ai_auth_mode', 'ai_api_key', 'ai_base_url', 'ai_model', 'ai_chatgpt_credentials')")
	if err != nil {
		return config, err
	}
	defer rows.Close()

	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return config, err
		}
		switch key {
		case "ai_auth_mode":
			config.AuthMode = value
		case "ai_api_key":
			config.APIKeySet = value != ""
		case "ai_base_url":
			if value != "" {
				config.BaseURL = value
			}
		case "ai_model":
			if value != "" {
				config.Model = value
			}
		case "ai_chatgpt_credentials":
			payload, decryptErr := a.db.Crypto().Decrypt(value)
			if decryptErr == nil {
				var credentials chatGPTCredentials
				if json.Unmarshal([]byte(payload), &credentials) == nil {
					config.ChatGPTConnected = credentials.AccessToken != "" && credentials.RefreshToken != ""
					config.ChatGPTEmail = credentials.Email
					config.ChatGPTPlanEnabled = containsString(credentials.Scopes, "chatgpt.tokens.use.direct")
				}
			}
		}
	}
	if config.AuthMode == "" {
		if config.APIKeySet {
			config.AuthMode = "api_key"
		} else {
			config.AuthMode = "chatgpt"
		}
	}
	return config, rows.Err()
}

func (a *AppService) SaveAIConfig(config models.AIConfig) error {
	baseURL := strings.TrimRight(strings.TrimSpace(config.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultAIBaseURL
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return errors.New("AI API URL must be a valid HTTPS URL")
	}
	model := strings.TrimSpace(config.Model)
	if model == "" {
		model = defaultAIModel
	}

	settings := map[string]string{
		"ai_auth_mode": strings.TrimSpace(config.AuthMode),
		"ai_base_url":  baseURL,
		"ai_model":     model,
	}
	if settings["ai_auth_mode"] != "api_key" && settings["ai_auth_mode"] != "chatgpt" {
		settings["ai_auth_mode"] = "chatgpt"
	}
	if config.APIKey != "" {
		encrypted, err := a.db.Crypto().Encrypt(strings.TrimSpace(config.APIKey))
		if err != nil {
			return fmt.Errorf("encrypt API key: %w", err)
		}
		settings["ai_api_key"] = encrypted
	}

	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for key, value := range settings {
		if _, err := tx.Exec(`INSERT INTO app_settings (key, value, updated_at) VALUES (?, ?, CURRENT_TIMESTAMP)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP`, key, value); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (a *AppService) ClearAIAPIKey() error {
	_, err := a.db.Exec("DELETE FROM app_settings WHERE key = 'ai_api_key'")
	return err
}

func (a *AppService) StartAIChat(requestID string, messages []models.AIChatMessage) error {
	if strings.TrimSpace(requestID) == "" {
		return errors.New("request ID is required")
	}
	if len(messages) == 0 {
		return errors.New("at least one message is required")
	}

	config, credential, baseURL, err := a.loadAICredential()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	aiRequestState.Lock()
	if previous := aiRequestState.cancel[requestID]; previous != nil {
		previous()
	}
	aiRequestState.cancel[requestID] = cancel
	aiRequestState.Unlock()

	defer func() {
		cancel()
		aiRequestState.Lock()
		delete(aiRequestState.cancel, requestID)
		aiRequestState.Unlock()
	}()

	requestBody := map[string]any{
		"model":        config.Model,
		"input":        messages,
		"instructions": "You are an SSH terminal assistant. Answer concisely. Put commands that can be run in the active terminal in fenced Markdown blocks labeled shell. Explain potentially destructive commands. Never claim a command was executed unless the user explicitly provides its output.",
		"stream":       true,
		"store":        false,
	}
	payload, err := json.Marshal(requestBody)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/responses", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+credential)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")

	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			a.emitAIEvent("ai:cancelled", requestID, nil)
			return nil
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return fmt.Errorf("OpenAI API returned %s: %s", resp.Status, extractAIError(body))
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	completed := false
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var event struct {
			Type           string `json:"type"`
			Delta          string `json:"delta"`
			SequenceNumber int    `json:"sequence_number"`
			Error          *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			continue
		}
		switch event.Type {
		case "response.output_text.delta":
			if event.Delta != "" {
				a.emitAIEvent("ai:delta", requestID, map[string]any{
					"delta":    event.Delta,
					"sequence": event.SequenceNumber,
				})
			}
		case "response.completed":
			completed = true
			a.emitAIEvent("ai:done", requestID, nil)
		case "response.failed", "error":
			message := "AI response failed"
			if event.Error != nil && event.Error.Message != "" {
				message = event.Error.Message
			}
			return errors.New(message)
		}
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, context.Canceled) {
			a.emitAIEvent("ai:cancelled", requestID, nil)
			return nil
		}
		return err
	}
	if !completed {
		a.emitAIEvent("ai:done", requestID, nil)
	}
	return nil
}

func (a *AppService) CancelAIChat(requestID string) {
	aiRequestState.Lock()
	cancel := aiRequestState.cancel[requestID]
	aiRequestState.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *AppService) loadAICredential() (models.AIConfig, string, string, error) {
	config, err := a.GetAIConfig()
	if err != nil {
		return config, "", "", err
	}
	if config.AuthMode == "chatgpt" {
		token, err := a.chatGPTAccessToken()
		if err != nil {
			return config, "", "", err
		}
		return config, token, chatGPTResource, nil
	}
	var encrypted string
	if err := a.db.QueryRow("SELECT value FROM app_settings WHERE key = 'ai_api_key'").Scan(&encrypted); err != nil {
		return config, "", "", errors.New("OpenAI API key is not configured")
	}
	apiKey, err := a.db.Crypto().Decrypt(encrypted)
	if err != nil || apiKey == "" {
		return config, "", "", errors.New("OpenAI API key could not be read")
	}
	return config, apiKey, config.BaseURL, nil
}

func (a *AppService) emitAIEvent(name, requestID string, extra map[string]any) {
	payload := map[string]any{"requestID": requestID}
	for key, value := range extra {
		payload[key] = value
	}
	a.wailsApp.Event.Emit(name, payload)
}

func extractAIError(body []byte) string {
	var response struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &response) == nil && response.Error.Message != "" {
		return response.Error.Message
	}
	text := strings.TrimSpace(string(body))
	if text == "" {
		return "empty error response"
	}
	return text
}
