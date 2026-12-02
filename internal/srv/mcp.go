package srv

import (
	"Buding-Harness/internal/web/model/request"
	"Buding-Harness/internal/web/model/response"
	pkgmcp "Buding-Harness/pkg/mcp"
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	defaultFetchToolsTimeout = 10 * time.Second

	reasonServerDisabled = "服务已禁用"
	reasonNoToolsExposed = "已连接，但该 MCP 服务未返回任何 tools"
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

// List 支持按名称模糊过滤与分页查询 MCP Server，并发探测当前页的工具数量并返回读取失败/无工具原因（不返回 tools 明细）。
func (s *McpService) List(ctx context.Context, req *request.McpListRequest) response.PageResponse[response.McpResponse] {
	if err := s.mgr.ReloadConfigs(); err != nil {
		slog.Warn("reload mcp config failed", slog.String("path", s.mgr.ConfigPath()), slog.String("error", err.Error()))
	}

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

	pagedNames := response.BuildPageResponse(names, page, pageSize)
	items := make([]response.McpResponse, len(pagedNames.Items))

	var wg sync.WaitGroup
	for i, name := range pagedNames.Items {
		cfg := cfgs[name]
		if cfg.Disabled {
			items[i] = buildSummary(name, cfg, false, 0, reasonServerDisabled)
			continue
		}

		wg.Add(1)
		go func(idx int, serverName string, serverCfg pkgmcp.ServerConfig) {
			defer wg.Done()
			routes, connected, reason := s.probeServerTools(ctx, serverName, serverCfg)
			items[idx] = buildSummary(serverName, serverCfg, connected, len(routes), reason)
		}(i, name, cfg)
	}
	wg.Wait()

	return response.PageResponse[response.McpResponse]{
		Items:     items,
		Total:     pagedNames.Total,
		Page:      pagedNames.Page,
		PageSize:  pagedNames.PageSize,
		TotalPage: pagedNames.TotalPage,
	}
}

// Get 查询单个 MCP Server 的完整配置，并实时连接 MCP 查询其全部工具能力与失败原因。
func (s *McpService) Get(ctx context.Context, name string) (*response.McpInfoResponse, error) {
	if err := s.mgr.ReloadConfigs(); err != nil {
		slog.Warn("reload mcp config failed", slog.String("path", s.mgr.ConfigPath()), slog.String("error", err.Error()))
	}

	cfg, ok := s.mgr.GetConfig(name)
	if !ok {
		return nil, response.NotFound("mcp server not found: " + name)
	}
	if cfg.Disabled {
		return buildInfo(name, cfg, false, nil, reasonServerDisabled), nil
	}

	routes, connected, reason := s.probeServerTools(ctx, name, cfg)
	return buildInfo(name, cfg, connected, routesToToolResponses(routes), reason), nil
}

// Create 新增 MCP Server 配置并在启用状态下立即建立连接。
func (s *McpService) Create(ctx context.Context, req *request.McpRequest) (*response.McpInfoResponse, error) {
	if _, exists := s.mgr.GetConfig(req.Name); exists {
		return nil, response.BadRequest("mcp server already exists: " + req.Name)
	}

	cfg := toServerConfig(req)
	if err := s.mgr.AddServer(ctx, req.Name, cfg); err != nil {
		return nil, response.Internal("add mcp server failed", err)
	}
	return s.Get(ctx, req.Name)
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
	return s.Get(ctx, req.Name)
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
	return s.Get(ctx, req.Key)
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

func (s *McpService) probeServerTools(ctx context.Context, name string, cfg pkgmcp.ServerConfig) ([]pkgmcp.ToolRoute, bool, string) {
	fetchCtx, cancel := context.WithTimeout(ctx, fetchTimeout(cfg))
	defer cancel()

	routes, connected, err := s.mgr.FetchServerTools(fetchCtx, name)
	if err != nil {
		slog.WarnContext(fetchCtx, "fetch mcp tools failed",
			slog.String("server", name),
			slog.String("error", err.Error()),
		)
		return routes, connected, err.Error()
	}
	if len(routes) == 0 {
		return routes, connected, reasonNoToolsExposed
	}
	return routes, connected, ""
}

func fetchTimeout(cfg pkgmcp.ServerConfig) time.Duration {
	if cfg.ToolTimeoutSec > 0 {
		return time.Duration(cfg.ToolTimeoutSec) * time.Second
	}
	return defaultFetchToolsTimeout
}

func routesToToolResponses(routes []pkgmcp.ToolRoute) []response.McpToolResponse {
	tools := make([]response.McpToolResponse, 0, len(routes))
	for _, r := range routes {
		item := response.McpToolResponse{
			FullName: r.FullName,
			Name:     r.OriginalName,
		}
		if r.Tool != nil {
			item.Description = r.Tool.Description
			item.InputSchema = r.Tool.InputSchema
		}
		tools = append(tools, item)
	}
	return tools
}

func buildSummary(name string, cfg pkgmcp.ServerConfig, connected bool, toolCount int, errMsg string) response.McpResponse {
	status := response.StatusEnabled
	if cfg.Disabled {
		status = response.StatusDisabled
	}
	return response.McpResponse{
		Name:      name,
		Type:      inferTransportType(cfg),
		Status:    status,
		Connected: connected,
		ToolCount: toolCount,
		Error:     errMsg,
	}
}

func buildInfo(name string, cfg pkgmcp.ServerConfig, connected bool, tools []response.McpToolResponse, errMsg string) *response.McpInfoResponse {
	if tools == nil {
		tools = []response.McpToolResponse{}
	}
	return &response.McpInfoResponse{
		McpResponse:    buildSummary(name, cfg, connected, len(tools), errMsg),
		Command:        cfg.Command,
		Args:           cfg.Args,
		Env:            cfg.Env,
		URL:            cfg.URL,
		Headers:        cfg.Headers,
		ToolTimeoutSec: cfg.ToolTimeoutSec,
		Tools:          tools,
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
