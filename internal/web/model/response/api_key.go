package response

import "time"

// APIKeyResponse 描述列表中的单条外部访问 Key 记录（不包含完整密钥）。
type APIKeyResponse struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"key_prefix"`
	StartAt    int64      `json:"start_at"`
	EndAt      int64      `json:"end_at"`
	Status     Status     `json:"status"` // 1=启用 0=禁用
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	LastUsedIP string     `json:"last_used_ip,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// APIKeyCreateResponse 描述创建外部访问 Key 时的响应（完整密钥仅返回这一次）。
type APIKeyCreateResponse struct {
	APIKeyResponse
	Key string `json:"key"`
}
