package srv

import (
	"Buding-Harness/internal/web/model/request"
	"Buding-Harness/internal/web/model/response"
	pkgmcp "Buding-Harness/pkg/mcp"
	"context"
	"slices"
	"strings"
)

// McpService 封装 MCP Server 的增删改查与启停状态管理。
type McpService struct {
	mgr *pkgmcp.Manager
}

// NewMcpService 创建 MCP 服务实例；mgr 为 nil 时默认使用全局 Manager。
func NewMcpService(mgr *pkgmcp.Manager) *McpService {
	if mgr == nil {
		mgr = pkgmcp.Global()
	}
	return &McpService{mgr: mgr}
}

// List 支持按名称模糊过滤与分页查询 MCP Server 及其连接状态和暴露的全部工具能力。
func (s *McpService) List(req *request.McpListRequest) response.PageResponse[response.McpResponse] {
	var (
		keyword  string
		page     int
		pageSize int
	)
	if req != nil {
		keyword = strings.ToLower(strings.TrimSpace(req.Name))
		page = req.Page
		pageSize = req.PageSize
	}

	cfgs := s.mgr.ListConfigs()
	names := make([]string, 0, len(cfgs))
	for name := range cfgs {
		if keyword != "" && !strings.Contains(strings.ToLower(name), keyword) {
			continue
		}
		names = append(names, name)
	}
	slices.Sort(names)

	toolsByServer := s.groupToolsByServer()
	all := make([]response.McpResponse, 0, len(names))
	for _, name := range names {
		all = append(all, s.buildSummary(name, cfgs[name], toolsByServer[name]))
	}
	return response.BuildPageResponse(all, page, pageSize)
}

// Get 查询单个 MCP Server 的完整配置与全部工具能力。
func (s *McpService) Get(name string) (*response.McpInfoResponse, error) {
	cfg, ok := s.mgr.GetConfig(name)
	if !ok {
		return nil, response.NotFound("mcp server not found: " + name)
	}
	return s.buildInfo(name, cfg, s.listServerTools(name)), nil
}

// Create 新增 MCP Server 配置并在启用状态下立即建立连接。
func (s *McpService) Create(ctx context.Context, req *request.McpRequest) (*response.McpInfoResponse, error) {
	if err := pkgmcp.ValidateServerName(req.Name); err != nil {
		return nil, response.BadRequest(err.Error())
	}
	if _, exists := s.mgr.GetConfig(req.Name); exists {
		return nil, response.BadRequest("mcp server already exists: " + req.Name)
	}

	cfg := toServerConfig(req)
	if err := s.mgr.AddServer(ctx, req.Name, cfg); err != nil {
		return nil, response.Internal("add mcp server failed", err)
	}
	return s.Get(req.Name)
}

// Update 修改已有 MCP Server 配置并热重启连接。
func (s *McpService) Update(ctx context.Context, req *request.McpRequest) (*response.McpInfoResponse, error) {
	if _, exists := s.mgr.GetConfig(req.Name); !exists {
		return nil, response.NotFound("mcp server not found: " + req.Name)
	}

	cfg := toServerConfig(req)
	if err := s.mgr.UpdateServer(ctx, req.Name, cfg); err != nil {
		return nil, response.Internal("update mcp server failed", err)
	}
	return s.Get(req.Name)
}

// UpdateStatus 切换 MCP Server 的启用/禁用状态（启用时立即重连，禁用时断开连接）。
func (s *McpService) UpdateStatus(ctx context.Context, req *response.StatusRequest) (*response.McpInfoResponse, error) {
	cfg, exists := s.mgr.GetConfig(req.Key)
	if !exists {
		return nil, response.NotFound("mcp server not found: " + req.Key)
	}

	cfg.Disabled = req.Status == response.StatusDisabled
	if err := s.mgr.UpdateServer(ctx, req.Key, cfg); err != nil {
		return nil, response.Internal("update mcp server status failed", err)
	}
	return s.Get(req.Key)
}

// Delete 删除 MCP Server 配置并关闭对应连接。
func (s *McpService) Delete(name string) error {
	if _, exists := s.mgr.GetConfig(name); !exists {
		return response.NotFound("mcp server not found: " + name)
	}
	if err := s.mgr.RemoveServer(name); err != nil {
		return response.Internal("delete mcp server failed", err)
	}
	return nil
}

func (s *McpService) groupToolsByServer() map[string][]response.McpToolResponse {
	routes := s.mgr.ListTools()
	grouped := make(map[string][]response.McpToolResponse)
	for _, r := range routes {
		grouped[r.ServerName] = append(grouped[r.ServerName], toToolResponse(r))
	}
	return grouped
}

func (s *McpService) listServerTools(name string) []response.McpToolResponse {
	routes := s.mgr.ListTools()
	tools := make([]response.McpToolResponse, 0)
	for _, r := range routes {
		if r.ServerName == name {
			tools = append(tools, toToolResponse(r))
		}
	}
	return tools
}

func (s *McpService) buildSummary(name string, cfg pkgmcp.ServerConfig, tools []response.McpToolResponse) response.McpResponse {
	if tools == nil {
		tools = []response.McpToolResponse{}
	}
	status := response.StatusEnabled
	if cfg.Disabled {
		status = response.StatusDisabled
	}
	return response.McpResponse{
		Name:      name,
		Type:      inferTransportType(cfg),
		Status:    status,
		Connected: s.mgr.IsConnected(name),
		ToolCount: len(tools),
		Tools:     tools,
	}
}

func (s *McpService) buildInfo(name string, cfg pkgmcp.ServerConfig, tools []response.McpToolResponse) *response.McpInfoResponse {
	return &response.McpInfoResponse{
		McpResponse:    s.buildSummary(name, cfg, tools),
		Command:        cfg.Command,
		Args:           cfg.Args,
		Env:            cfg.Env,
		URL:            cfg.URL,
		Headers:        cfg.Headers,
		ToolTimeoutSec: cfg.ToolTimeoutSec,
	}
}

func toServerConfig(req *request.McpRequest) pkgmcp.ServerConfig {
	return pkgmcp.ServerConfig{
		Type:           strings.TrimSpace(req.Type),
		Command:        strings.TrimSpace(req.Command),
		Args:           req.Args,
		Env:            req.Env,
		URL:            strings.TrimSpace(req.URL),
		Headers:        req.Headers,
		ToolTimeoutSec: req.ToolTimeoutSec,
		Disabled:       req.Disabled,
	}
}

func toToolResponse(r pkgmcp.ToolRoute) response.McpToolResponse {
	item := response.McpToolResponse{
		FullName: r.FullName,
		Name:     r.OriginalName,
	}
	if r.Tool != nil {
		item.Description = r.Tool.Description
		item.InputSchema = r.Tool.InputSchema
	}
	return item
}

func inferTransportType(cfg pkgmcp.ServerConfig) string {
	t := strings.ToLower(strings.TrimSpace(cfg.Type))
	if t != "" {
		return t
	}
	if cfg.URL != "" {
		return "http"
	}
	if cfg.Command != "" {
		return "stdio"
	}
	return ""
}
