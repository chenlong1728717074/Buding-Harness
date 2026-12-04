package request

import (
	"errors"
	"strings"
)

// ModelProviderListRequest 用于分页及按名称模糊查询模型供应商列表。
type ModelProviderListRequest struct {
	PageQuery
	Name string `form:"name" binding:"omitempty,max=128"`
}

// ModelProviderRequest 用于新增或修改模型供应商配置。
type ModelProviderRequest struct {
	ID       string `json:"id" uri:"id" binding:"omitempty,max=64"`
	Name     string `json:"name" binding:"required,max=128"`
	Protocol string `json:"protocol" binding:"omitempty,oneof=openai anthropic gemini"`
	BaseURL  string `json:"base_url" binding:"required,url,max=512"`
	APIKey   string `json:"api_key" binding:"omitempty,max=1024"`
	Enabled  *bool  `json:"enabled"`
}

// Validate 执行跨字段与空白校验。
func (r *ModelProviderRequest) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return errors.New("name 不能为空")
	}
	if strings.TrimSpace(r.BaseURL) == "" {
		return errors.New("base_url 不能为空")
	}
	return nil
}

// ModelProviderIDRequest 用于按 ID 查询或删除单个供应商。
type ModelProviderIDRequest struct {
	ID string `uri:"id" form:"id" binding:"required,max=64"`
}
