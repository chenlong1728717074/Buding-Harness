package api

import (
	"Buding-Harness/internal/srv"
	"Buding-Harness/internal/web/model/request"
	"Buding-Harness/internal/web/model/response"
	"context"

	"github.com/gin-gonic/gin"
)

// AgentApi 提供智能体岗位的增删改查与启停状态接口。
type AgentApi struct {
	srv *srv.AgentService
}

// NewAgentApi 创建智能体接口控制器并注册路由。
func NewAgentApi(group *gin.RouterGroup, agentSrv *srv.AgentService) *AgentApi {
	a := &AgentApi{srv: agentSrv}
	a.Register(group)
	return a
}

// Register 挂载智能体管理路由。
func (a *AgentApi) Register(g *gin.RouterGroup) {
	g.GET("", Handle(a.List))
	g.GET("/:id", Handle(a.Get))
	g.POST("", Handle(a.Create))
	g.PUT("/status", Handle(a.UpdateStatus))
	g.PUT("/:id", Handle(a.Update))
	g.DELETE("/:id", HandleNoResp(a.Delete))
}

// List 分页及按名称模糊查询智能体列表。
func (a *AgentApi) List(ctx context.Context, req *request.AgentListRequest) (response.PageResponse[response.AgentResponse], error) {
	return a.srv.List(ctx, req)
}

// Get 查询单个智能体详情。
func (a *AgentApi) Get(ctx context.Context, req *request.AgentIDRequest) (*response.AgentResponse, error) {
	return a.srv.Get(ctx, req.ID)
}

// Create 新增智能体配置。
func (a *AgentApi) Create(ctx context.Context, req *request.AgentRequest) (*response.AgentResponse, error) {
	return a.srv.Create(ctx, req)
}

// Update 修改智能体配置。
func (a *AgentApi) Update(ctx context.Context, req *request.AgentRequest) (*response.AgentResponse, error) {
	return a.srv.Update(ctx, req)
}

// UpdateStatus 启用或禁用指定智能体。
func (a *AgentApi) UpdateStatus(ctx context.Context, req *response.StatusRequest) (*response.AgentResponse, error) {
	return a.srv.UpdateStatus(ctx, req)
}

// Delete 删除智能体（直接返回 error）。
func (a *AgentApi) Delete(ctx context.Context, req *request.AgentIDRequest) error {
	return a.srv.Delete(ctx, req.ID)
}
