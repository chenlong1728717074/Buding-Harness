package response

// McpToolResponse 描述单个 MCP Server 暴露的工具能力。
type McpToolResponse struct {
	FullName    string `json:"full_name"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	InputSchema any    `json:"input_schema,omitempty"`
}

// McpResponse 描述列表中的单个 MCP Server 概览（列表不查询 tools）。
type McpResponse struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Status    Status `json:"status"`    // 1=启用 0=禁用
	Connected bool   `json:"connected"` // 当前是否已建立连接
}

// McpInfoResponse 描述单个 MCP Server 的完整配置与实时查询出的全部工具能力。
type McpInfoResponse struct {
	McpResponse
	Command        string            `json:"command,omitempty"`
	Args           []string          `json:"args,omitempty"`
	Env            map[string]string `json:"env,omitempty"`
	URL            string            `json:"url,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	ToolTimeoutSec int               `json:"tool_timeout,omitempty"`
	ToolCount      int               `json:"tool_count"`
	Tools          []McpToolResponse `json:"tools"`
}
