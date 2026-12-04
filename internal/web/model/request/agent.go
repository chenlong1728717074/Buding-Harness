package request

import (
	"errors"
	"regexp"
	"strings"
)

var reAgentID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

// AgentListRequest 用于分页及按名称模糊查询智能体列表。
type AgentListRequest struct {
	PageQuery
	Name string `form:"name" binding:"omitempty,max=128"`
}

// AgentRequest 用于新增或修改智能体配置。
type AgentRequest struct {
	ID           string   `json:"id" uri:"id" binding:"required,max=64"`
	Name         string   `json:"name" binding:"required,max=128"`
	Description  string   `json:"description" binding:"omitempty,max=2000"`
	SystemPrompt string   `json:"system_prompt" binding:"omitempty,max=32000"`
	ModelID      string   `json:"model_id" binding:"omitempty,max=64"`
	Skills       []string `json:"skills"`
	Mcps         []string `json:"mcps"`
	Tools        []string `json:"tools"`
	SubAgents    []string `json:"sub_agents"`
	MaxSteps     int      `json:"max_steps" binding:"omitempty,min=1,max=200"`
	MaxDepth     *int     `json:"max_depth" binding:"omitempty,min=0,max=5"`
	Enabled      *bool    `json:"enabled"`
}

// Validate 校验智能体 ID 格式与名称。
func (r *AgentRequest) Validate() error {
	id := strings.TrimSpace(r.ID)
	if !reAgentID.MatchString(id) {
		return errors.New("id 仅允许字母、数字、连字符和下划线，且须以字母或数字开头")
	}
	if strings.TrimSpace(r.Name) == "" {
		return errors.New("name 不能为空")
	}
	return nil
}

// AgentIDRequest 用于按 ID 查询或删除单个智能体。
type AgentIDRequest struct {
	ID string `uri:"id" form:"id" binding:"required,max=64"`
}
