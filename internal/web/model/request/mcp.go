package request

// McpListRequest 用于分页及按名称模糊查询 MCP Server 列表。
type McpListRequest struct {
	PageQuery
	Name string `form:"name"`
}

// McpRequest 用于新增或修改单个 MCP Server 配置。
type McpRequest struct {
	Name           string            `json:"name" uri:"name" binding:"required"`
	Type           string            `json:"type"`
	Command        string            `json:"command"`
	Args           []string          `json:"args"`
	Env            map[string]string `json:"env"`
	URL            string            `json:"url"`
	Headers        map[string]string `json:"headers"`
	ToolTimeoutSec int               `json:"tool_timeout"`
	Disabled       bool              `json:"disabled"`
}

// McpNameRequest 用于按名称查询或删除单个 MCP Server。
type McpNameRequest struct {
	Name string `uri:"name" form:"name" binding:"required"`
}
