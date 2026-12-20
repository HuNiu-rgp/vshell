package app

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/pkg/browser"

	"vshell/internal/models"
)

const (
	chatGPTAuthorizeURL = "https://auth.openai.com/api/accounts/authorize"
	chatGPTTokenURL     = "https://auth.openai.com/api/accounts/oauth/token"
	chatGPTIssuer       = "https://auth.openai.com"
	chatGPTResource     = "https://api.openai.com/v1"
	chatGPTScope        = "openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"
)

type chatGPTCredentials struct {
	Email        string   `json:"email"`
	Subject      string   `json:"subject"`
	ClientID     string   `json:"client_id"`
	HostID       string   `json:"ext_agent_host_id"`
	IDToken      string   `json:"id_token"`
	AccessToken  string   `json:"access_token"`
	RefreshToken string   `json:"refresh_token"`
	Scopes       []string `json:"scopes"`
	ExpiresAt    int64    `json:"expires_at"`
}

type chatGPTTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
}

type chatGPTIDClaims struct {
	Issuer   string          `json:"iss"`
	Subject  string          `json:"sub"`
	Audience json.RawMessage `json:"aud"`
	Expires  int64           `json:"exp"`
	Nonce    string          `json:"nonce"`
	Email    string          `json:"email"`
}

var chatGPTAuthMutex sync.Mutex

func (a *AppService) StartChatGPTLogin() error {
	chatGPTAuthMutex.Lock()
	defer chatGPTAuthMutex.Unlock()

	hostID, err := a.getOrCreateChatGPTHostID()
	if err != nil {
		return err
	}
	state, err := randomBase64URL(32)
	if err != nil {
		return err
	}
	nonce, err := randomBase64URL(32)
	if err != nil {
		return err
	}
	verifier, err := randomBase64URL(64)
	if err != nil {
		return err
	}
	challengeBytes := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(challengeBytes[:])

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("start ChatGPT callback listener: %w", err)
	}
	defer listener.Close()
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/auth/callback", listener.Addr().(*net.TCPAddr).Port)

	result := make(chan url.Values, 1)
	server := &http.Server{ReadHeaderTimeout: 10 * time.Second}
	mux := http.NewServeMux()
	mux.HandleFunc("/auth/callback", func(w http.ResponseWriter, r *http.Request) {
		select {
		case result <- r.URL.Query():
		default:
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "<!doctype html><meta charset=utf-8><title>vShell</title><style>body{font:16px system-ui;padding:48px;text-align:center;background:#111827;color:#e5e7eb}</style><h2>ChatGPT 授权已返回 vShell</h2><p>现在可以关闭此页面。</p>")
	})
	server.Handler = mux
	go func() { _ = server.Serve(listener) }()
	defer server.Shutdown(context.Background())

	params := url.Values{
		"client_id":             {"dynamic_agent_client"},
		"agent_name_hint":       {"vShell"},
		"ext_agent_host_id":     {hostID},
		"response_type":         {"code"},
		"redirect_uri":          {redirectURI},
		"scope":                 {chatGPTScope},
		"resource":              {chatGPTResource},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge_method": {"S256"},
		"code_challenge":        {challenge},
	}
	if err := browser.OpenURL(chatGPTAuthorizeURL + "?" + params.Encode()); err != nil {
		return fmt.Errorf("open ChatGPT sign-in: %w", err)
	}

	var callback url.Values
	select {
	case callback = <-result:
	case <-time.After(5 * time.Minute):
		return errors.New("ChatGPT sign-in timed out")
	}
	if callback.Get("state") != state {
		return errors.New("ChatGPT sign-in state validation failed")
	}
	if oauthError := callback.Get("error"); oauthError != "" {
		return fmt.Errorf("ChatGPT sign-in was not completed: %s", oauthError)
	}
	code := callback.Get("code")
	clientID := callback.Get("client_id")
	if code == "" || clientID == "" || clientID == "dynamic_agent_client" {
		return errors.New("ChatGPT registration returned an incomplete authorization result")
	}

	tokens, err := exchangeChatGPTCode(code, clientID, verifier, redirectURI)
	if err != nil {
		return err
	}
	claims, err := validateChatGPTIDToken(tokens.IDToken, clientID, nonce)
	if err != nil {
		return err
	}
	scopes := strings.Fields(tokens.Scope)
	if !containsString(scopes, "chatgpt.tokens.use.direct") {
		return errors.New("ChatGPT plan usage permission was not granted")
	}
	credentials := chatGPTCredentials{
		Email:        claims.Email,
		Subject:      claims.Subject,
		ClientID:     clientID,
		HostID:       hostID,
		IDToken:      tokens.IDToken,
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		Scopes:       scopes,
		ExpiresAt:    time.Now().Unix() + tokens.ExpiresIn,
	}
	if err := a.saveChatGPTCredentials(credentials); err != nil {
		return err
	}
	_, err = a.db.Exec(`INSERT INTO app_settings (key, value, updated_at) VALUES ('ai_auth_mode', 'chatgpt', CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP`)
	return err
}

func (a *AppService) SignOutChatGPT() error {
	chatGPTAuthMutex.Lock()
	defer chatGPTAuthMutex.Unlock()
	var revokeErr error
	credentials, err := a.loadChatGPTCredentials()
	if err == nil && credentials.RefreshToken != "" {
		form := url.Values{
			"token":           {credentials.RefreshToken},
			"token_type_hint": {"refresh_token"},
			"client_id":       {credentials.ClientID},
		}
		req, _ := http.NewRequest(http.MethodPost, chatGPTIssuer+"/api/accounts/oauth/revoke", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, requestErr := (&http.Client{Timeout: 15 * time.Second}).Do(req)
		if requestErr != nil {
			revokeErr = requestErr
		} else {
			resp.Body.Close()
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				revokeErr = fmt.Errorf("revocation endpoint returned %s", resp.Status)
			}
		}
	}
	_, deleteErr := a.db.Exec("DELETE FROM app_settings WHERE key = 'ai_chatgpt_credentials'")
	if deleteErr != nil {
		return deleteErr
	}
	if revokeErr != nil {
		return fmt.Errorf("signed out locally, but remote revocation was not confirmed: %w", revokeErr)
	}
	return nil
}

func (a *AppService) ListChatGPTModels() ([]models.AIModelOption, error) {
	token, err := a.chatGPTAccessToken()
	if err != nil {
		return nil, err
	}
	req, _ := http.NewRequest(http.MethodGet, chatGPTResource+"/models", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return nil, fmt.Errorf("list ChatGPT models: %s", extractAIError(body))
	}
	var catalog struct {
		Models []struct {
			Slug        string `json:"slug"`
			DisplayName string `json:"display_name"`
			Visibility  string `json:"visibility"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&catalog); err != nil {
		return nil, err
	}
	options := make([]models.AIModelOption, 0, len(catalog.Models))
	for _, model := range catalog.Models {
		if model.Visibility == "list" && model.Slug != "" {
			label := model.DisplayName
			if label == "" {
				label = model.Slug
			}
			options = append(options, models.AIModelOption{Label: label, Value: model.Slug})
		}
	}
	return options, nil
}

func (a *AppService) chatGPTAccessToken() (string, error) {
	chatGPTAuthMutex.Lock()
	defer chatGPTAuthMutex.Unlock()
	credentials, err := a.loadChatGPTCredentials()
	if err != nil {
		return "", errors.New("ChatGPT is not connected")
	}
	if credentials.ExpiresAt > time.Now().Add(time.Minute).Unix() {
		return credentials.AccessToken, nil
	}
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {credentials.ClientID},
		"refresh_token": {credentials.RefreshToken},
		"resource":      {chatGPTResource},
	}
	tokens, err := requestChatGPTTokens(form, false)
	if err != nil {
		return "", fmt.Errorf("refresh ChatGPT session: %w", err)
	}
	credentials.AccessToken = tokens.AccessToken
	credentials.ExpiresAt = time.Now().Unix() + tokens.ExpiresIn
	if tokens.RefreshToken != "" {
		credentials.RefreshToken = tokens.RefreshToken
	}
	if tokens.IDToken != "" {
		credentials.IDToken = tokens.IDToken
	}
	if tokens.Scope != "" {
		credentials.Scopes = strings.Fields(tokens.Scope)
	}
	if err := a.saveChatGPTCredentials(credentials); err != nil {
		return "", err
	}
	return credentials.AccessToken, nil
}

func exchangeChatGPTCode(code, clientID, verifier, redirectURI string) (chatGPTTokenResponse, error) {
	return requestChatGPTTokens(url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {redirectURI},
		"resource":      {chatGPTResource},
	}, true)
}

func requestChatGPTTokens(form url.Values, requireIdentity bool) (chatGPTTokenResponse, error) {
	var tokens chatGPTTokenResponse
	req, _ := http.NewRequest(http.MethodPost, chatGPTTokenURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return tokens, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return tokens, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return tokens, fmt.Errorf("token endpoint returned %s: %s", resp.Status, extractAIError(body))
	}
	if err := json.Unmarshal(body, &tokens); err != nil {
		return tokens, err
	}
	if tokens.AccessToken == "" || (requireIdentity && (tokens.RefreshToken == "" || tokens.IDToken == "")) {
		return tokens, errors.New("token endpoint returned incomplete credentials")
	}
	return tokens, nil
}

func validateChatGPTIDToken(token, clientID, nonce string) (chatGPTIDClaims, error) {
	var claims chatGPTIDClaims
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return claims, errors.New("invalid ChatGPT ID token")
	}
	var header struct {
		Algorithm string `json:"alg"`
		KeyID     string `json:"kid"`
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || json.Unmarshal(headerBytes, &header) != nil || header.Algorithm != "RS256" || header.KeyID == "" {
		return claims, errors.New("unsupported ChatGPT ID token header")
	}
	key, err := fetchOpenAIJWK(header.KeyID)
	if err != nil {
		return claims, err
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return claims, err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature); err != nil {
		return claims, errors.New("ChatGPT ID token signature validation failed")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(payload, &claims) != nil {
		return claims, errors.New("invalid ChatGPT ID token claims")
	}
	if claims.Issuer != chatGPTIssuer || claims.Expires <= time.Now().Unix() || claims.Nonce != nonce || !audienceContains(claims.Audience, clientID) || claims.Subject == "" {
		return claims, errors.New("ChatGPT ID token claim validation failed")
	}
	return claims, nil
}

func fetchOpenAIJWK(keyID string) (*rsa.PublicKey, error) {
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Get(chatGPTIssuer + "/.well-known/jwks.json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var set struct {
		Keys []struct {
			KeyID string `json:"kid"`
			Type  string `json:"kty"`
			N     string `json:"n"`
			E     string `json:"e"`
		} `json:"keys"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&set) != nil {
		return nil, errors.New("could not load OpenAI signing keys")
	}
	for _, item := range set.Keys {
		if item.KeyID != keyID || item.Type != "RSA" {
			continue
		}
		nBytes, err := base64.RawURLEncoding.DecodeString(item.N)
		if err != nil {
			return nil, err
		}
		eBytes, err := base64.RawURLEncoding.DecodeString(item.E)
		if err != nil || len(eBytes) == 0 || len(eBytes) > 4 {
			return nil, errors.New("invalid OpenAI signing key")
		}
		padded := make([]byte, 4)
		copy(padded[4-len(eBytes):], eBytes)
		return &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: int(binary.BigEndian.Uint32(padded))}, nil
	}
	return nil, errors.New("OpenAI signing key was not found")
}

func (a *AppService) getOrCreateChatGPTHostID() (string, error) {
	var hostID string
	if err := a.db.QueryRow("SELECT value FROM app_settings WHERE key = 'ai_chatgpt_host_id'").Scan(&hostID); err == nil && hostID != "" {
		return hostID, nil
	}
	hostID = "urn:uuid:" + uuid.NewString()
	_, err := a.db.Exec(`INSERT INTO app_settings (key, value, updated_at) VALUES ('ai_chatgpt_host_id', ?, CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP`, hostID)
	return hostID, err
}

func (a *AppService) saveChatGPTCredentials(credentials chatGPTCredentials) error {
	payload, err := json.Marshal(credentials)
	if err != nil {
		return err
	}
	encrypted, err := a.db.Crypto().Encrypt(string(payload))
	if err != nil {
		return err
	}
	_, err = a.db.Exec(`INSERT INTO app_settings (key, value, updated_at) VALUES ('ai_chatgpt_credentials', ?, CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP`, encrypted)
	return err
}

func (a *AppService) loadChatGPTCredentials() (chatGPTCredentials, error) {
	var credentials chatGPTCredentials
	var encrypted string
	if err := a.db.QueryRow("SELECT value FROM app_settings WHERE key = 'ai_chatgpt_credentials'").Scan(&encrypted); err != nil {
		return credentials, err
	}
	payload, err := a.db.Crypto().Decrypt(encrypted)
	if err != nil {
		return credentials, err
	}
	err = json.Unmarshal([]byte(payload), &credentials)
	return credentials, err
}

func randomBase64URL(size int) (string, error) {
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func containsString(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func audienceContains(raw json.RawMessage, expected string) bool {
	var single string
	if json.Unmarshal(raw, &single) == nil {
		return single == expected
	}
	var multiple []string
	return json.Unmarshal(raw, &multiple) == nil && containsString(multiple, expected)
}
