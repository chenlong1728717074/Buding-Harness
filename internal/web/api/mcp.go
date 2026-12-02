package api

import (
	"Buding-Harness/internal/srv"
	"Buding-Harness/internal/web/model/request"
	"Buding-Harness/internal/web/model/response"
	"context"

	"github.com/gin-gonic/gin"
)

// McpApi 提供 MCP Server 的增删改查与启停状态接口。
type McpApi struct {
	srv *srv.McpService
}

// NewMcpApi 创建 MCP 接口控制器并注册路由。
func NewMcpApi(group *gin.RouterGroup, mcpSrv *srv.McpService) *McpApi {
	a := &McpApi{srv: mcpSrv}
	a.Register(group)
	return a
}

// Register 挂载 MCP 管理路由。
func (a *McpApi) Register(g *gin.RouterGroup) {
	g.GET("", Handle(a.List))
	g.GET("/:name", Handle(a.Get))
	g.POST("", Handle(a.Create))
	g.PUT("/status", Handle(a.UpdateStatus))
	g.PUT("/:name", Handle(a.Update))
	g.DELETE("/:name", HandleMsg(a.Delete))
}

// List 分页及按名称模糊查询 MCP Server 及其暴露的所有工具能力。
func (a *McpApi) List(_ context.Context, req *request.McpListRequest) (response.PageResponse[response.McpResponse], error) {
	return a.srv.List(req), nil
}

// Get 查询单个 MCP Server 详情及其全部工具能力。
func (a *McpApi) Get(_ context.Context, req *request.McpNameRequest) (*response.McpInfoResponse, error) {
	return a.srv.Get(req.Name)
}

// Create 新增 MCP Server。
func (a *McpApi) Create(ctx context.Context, req *request.McpRequest) (*response.McpInfoResponse, error) {
	return a.srv.Create(ctx, req)
}

// Update 修改 MCP Server 配置并热重启。
func (a *McpApi) Update(ctx context.Context, req *request.McpRequest) (*response.McpInfoResponse, error) {
	return a.srv.Update(ctx, req)
}

// UpdateStatus 启用或禁用指定 MCP Server。
func (a *McpApi) UpdateStatus(ctx context.Context, req *response.StatusRequest) (*response.McpInfoResponse, error) {
	return a.srv.UpdateStatus(ctx, req)
}

// Delete 删除 MCP Server。
func (a *McpApi) Delete(_ context.Context, req *request.McpNameRequest) (string, error) {
	if err := a.srv.Delete(req.Name); err != nil {
		return "", err
	}
	return "删除成功", nil
}
