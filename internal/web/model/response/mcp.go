package response

// McpToolResponse 描述单个 MCP Server 暴露的工具能力。
type McpToolResponse struct {
	FullName    string `json:"full_name"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	InputSchema any    `json:"input_schema,omitempty"`
}

// McpResponse 描述列表中的单个 MCP Server 概览（包含工具数量与不可用/读取失败原因，不返回 tools 明细）。
type McpResponse struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Status    Status `json:"status"`    // 1=启用 0=禁用
	Connected bool   `json:"connected"` // 当前是否已建立连接
	ToolCount int    `json:"tool_count"`
	Error     string `json:"error,omitempty"` // 读不出 tools 或读取失败时的原因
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
	Tools          []McpToolResponse `json:"tools"`
}
