package request

import (
	"errors"
	"strings"
)

// LLMModelListRequest 用于分页、按供应商或名称模糊查询模型列表。
type LLMModelListRequest struct {
	PageQuery
	ProviderID string `form:"provider_id" binding:"omitempty,max=64"`
	Name       string `form:"name" binding:"omitempty,max=128"`
}

// LLMModelRequest 用于新增或修改模型配置。
type LLMModelRequest struct {
	ID              string `json:"id" uri:"id" binding:"omitempty,max=64"`
	ProviderID      string `json:"provider_id" binding:"required,max=64"`
	ModelName       string `json:"model_name" binding:"required,max=128"`
	DisplayName     string `json:"display_name" binding:"omitempty,max=128"`
	ContextWindow   int    `json:"context_window" binding:"omitempty,min=1024,max=10000000"`
	MaxOutputTokens int    `json:"max_output_tokens" binding:"omitempty,min=64,max=1000000"`
	SupportsTools   *bool  `json:"supports_tools"`
	SupportsVision  *bool  `json:"supports_vision"`
	IsDefault       *bool  `json:"is_default"`
	Enabled         *bool  `json:"enabled"`
}

// Validate 执行模型参数业务校验。
func (r *LLMModelRequest) Validate() error {
	if strings.TrimSpace(r.ProviderID) == "" {
		return errors.New("provider_id 不能为空")
	}
	if strings.TrimSpace(r.ModelName) == "" {
		return errors.New("model_name 不能为空")
	}
	if r.ContextWindow > 0 && r.MaxOutputTokens > 0 && r.MaxOutputTokens > r.ContextWindow {
		return errors.New("max_output_tokens 不能大于 context_window")
	}
	return nil
}

// LLMModelIDRequest 用于按 ID 查询、设为默认或删除单个模型。
type LLMModelIDRequest struct {
	ID string `uri:"id" form:"id" binding:"required,max=64"`
}
