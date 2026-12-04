package response

import "time"

// LLMModelResponse 描述对外返回的模型详情。
type LLMModelResponse struct {
	ID              string    `json:"id"`
	ProviderID      string    `json:"provider_id"`
	ProviderName    string    `json:"provider_name,omitempty"`
	ModelName       string    `json:"model_name"`
	DisplayName     string    `json:"display_name"`
	ContextWindow   int       `json:"context_window"`
	MaxOutputTokens int       `json:"max_output_tokens"`
	SupportsTools   bool      `json:"supports_tools"`
	SupportsVision  bool      `json:"supports_vision"`
	IsDefault       bool      `json:"is_default"`
	Status          Status    `json:"status"` // 1=启用 0=禁用
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}
