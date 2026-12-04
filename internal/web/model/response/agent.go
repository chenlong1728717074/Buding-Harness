package response

import "time"

// AgentResponse 描述对外返回的智能体配置详情。
type AgentResponse struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	SystemPrompt string    `json:"system_prompt"`
	ModelID      string    `json:"model_id"`
	ModelName    string    `json:"model_name,omitempty"`
	Skills       []string  `json:"skills"`
	Mcps         []string  `json:"mcps"`
	Tools        []string  `json:"tools"`
	SubAgents    []string  `json:"sub_agents"`
	MaxSteps     int       `json:"max_steps"`
	MaxDepth     int       `json:"max_depth"`
	Status       Status    `json:"status"` // 1=启用 0=禁用
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}
