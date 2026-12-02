package request

import (
	pkgmcp "Buding-Harness/pkg/mcp"
	"errors"
	"strings"
)

// McpListRequest 用于分页及按名称模糊查询 MCP Server 列表。
type McpListRequest struct {
	PageQuery
	Name string `form:"name" binding:"omitempty,max=64"`
}

// McpRequest 用于新增或修改单个 MCP Server 配置。
type McpRequest struct {
	Name           string            `json:"name" uri:"name" binding:"required,max=32"`
	Type           string            `json:"type" binding:"omitempty,oneof=stdio sse http streamable-http streamable_http streamablehttp"`
	Command        string            `json:"command" binding:"omitempty,max=512"`
	Args           []string          `json:"args"`
	Env            map[string]string `json:"env"`
	URL            string            `json:"url" binding:"omitempty,url"`
	Headers        map[string]string `json:"headers"`
	ToolTimeoutSec int               `json:"tool_timeout" binding:"omitempty,min=1,max=600"`
	Disabled       bool              `json:"disabled"`
}

// Validate 执行跨字段业务参数校验（与 Gin binding tag 校验联动）。
func (r *McpRequest) Validate() error {
	if err := pkgmcp.ValidateServerName(strings.TrimSpace(r.Name)); err != nil {
		return err
	}

	t := strings.ToLower(strings.TrimSpace(r.Type))
	cmd := strings.TrimSpace(r.Command)
	url := strings.TrimSpace(r.URL)

	switch t {
	case "stdio":
		if cmd == "" {
			return errors.New("type 为 stdio 时 command 不能为空")
		}
	case "sse", "http", "streamable-http", "streamable_http", "streamablehttp":
		if url == "" {
			return errors.New("type 为 http/sse 时 url 不能为空")
		}
	case "":
		if cmd == "" && url == "" {
			return errors.New("command 和 url 不能同时为空")
		}
	}
	return nil
}

// McpNameRequest 用于按名称查询或删除单个 MCP Server。
type McpNameRequest struct {
	Name string `uri:"name" form:"name" binding:"required,max=32"`
}
