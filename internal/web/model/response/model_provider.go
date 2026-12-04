package response

import "time"

// ModelProviderResponse 描述对外返回的模型供应商信息（APIKey 做脱敏展示）。
type ModelProviderResponse struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Protocol     string    `json:"protocol"`
	BaseURL      string    `json:"base_url"`
	APIKeyMasked string    `json:"api_key_masked,omitempty"`
	HasAPIKey    bool      `json:"has_api_key"`
	ModelCount   int64     `json:"model_count"`
	Status       Status    `json:"status"` // 1=启用 0=禁用
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}
