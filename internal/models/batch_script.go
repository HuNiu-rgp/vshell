package models

type BatchScriptResult struct {
	ConnectionID   string `json:"connection_id"`
	ConnectionName string `json:"connection_name"`
	Host           string `json:"host"`
	Output         string `json:"output"`
	Error          string `json:"error,omitempty"`
	Success        bool   `json:"success"`
}
