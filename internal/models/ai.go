package models

type AIConfig struct {
	AuthMode           string `json:"auth_mode"`
	APIKeySet          bool   `json:"api_key_set"`
	APIKey             string `json:"api_key,omitempty"`
	BaseURL            string `json:"base_url"`
	Model              string `json:"model"`
	ChatGPTConnected   bool   `json:"chatgpt_connected"`
	ChatGPTEmail       string `json:"chatgpt_email,omitempty"`
	ChatGPTPlanEnabled bool   `json:"chatgpt_plan_enabled"`
}

type AIModelOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type AIChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
