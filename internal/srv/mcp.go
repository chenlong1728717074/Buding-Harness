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

const defaultListFetchTimeout = 10 * time.Second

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

// List 支持按名称模糊过滤与分页查询 MCP Server，并对当前页已启用的 MCP 并发连接查询实时工具列表。
func (s *McpService) List(ctx context.Context, req *request.McpListRequest) response.PageResponse[response.McpResponse] {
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

	// 先对名称分页，只对当前页的 MCP Server 发起实时连接与工具查询
	pagedNames := response.BuildPageResponse(names, page, pageSize)
	items := make([]response.McpResponse, len(pagedNames.Items))

	fetchCtx, cancel := context.WithTimeout(ctx, defaultListFetchTimeout)
	defer cancel()

	var wg sync.WaitGroup
	for i, name := range pagedNames.Items {
		cfg := cfgs[name]
		wg.Add(1)
		go func(idx int, serverName string, serverCfg pkgmcp.ServerConfig) {
			defer wg.Done()
			routes, connected, err := s.mgr.FetchServerTools(fetchCtx, serverName)
			if err != nil {
				slog.WarnContext(fetchCtx, "fetch mcp tools failed",
					slog.String("server", serverName),
					slog.String("error", err.Error()),
				)
			}
			items[idx] = buildSummary(serverName, serverCfg, connected, routesToToolResponses(routes))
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

// Get 查询单个 MCP Server 的完整配置与实时工具能力。
func (s *McpService) Get(ctx context.Context, name string) (*response.McpInfoResponse, error) {
	cfg, ok := s.mgr.GetConfig(name)
	if !ok {
		return nil, response.NotFound("mcp server not found: " + name)
	}

	fetchCtx, cancel := context.WithTimeout(ctx, defaultListFetchTimeout)
	defer cancel()

	routes, connected, err := s.mgr.FetchServerTools(fetchCtx, name)
	if err != nil {
		slog.WarnContext(fetchCtx, "fetch mcp tools failed",
			slog.String("server", name),
			slog.String("error", err.Error()),
		)
	}
	return buildInfo(name, cfg, connected, routesToToolResponses(routes)), nil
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

func buildSummary(name string, cfg pkgmcp.ServerConfig, connected bool, tools []response.McpToolResponse) response.McpResponse {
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
		Connected: connected,
		ToolCount: len(tools),
		Tools:     tools,
	}
}

func buildInfo(name string, cfg pkgmcp.ServerConfig, connected bool, tools []response.McpToolResponse) *response.McpInfoResponse {
	return &response.McpInfoResponse{
		McpResponse:    buildSummary(name, cfg, connected, tools),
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
