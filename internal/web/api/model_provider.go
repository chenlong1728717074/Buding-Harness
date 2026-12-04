package api

import (
	"Buding-Harness/internal/srv"
	"Buding-Harness/internal/web/model/request"
	"Buding-Harness/internal/web/model/response"
	"context"

	"github.com/gin-gonic/gin"
)

// ModelProviderApi 提供大模型供应商的增删改查与启停状态接口。
type ModelProviderApi struct {
	srv *srv.ModelProviderService
}

// NewModelProviderApi 创建供应商接口控制器并注册路由。
func NewModelProviderApi(group *gin.RouterGroup, providerSrv *srv.ModelProviderService) *ModelProviderApi {
	a := &ModelProviderApi{srv: providerSrv}
	a.Register(group)
	return a
}

// Register 挂载模型供应商管理路由。
func (a *ModelProviderApi) Register(g *gin.RouterGroup) {
	g.GET("", Handle(a.List))
	g.GET("/:id", Handle(a.Get))
	g.POST("", Handle(a.Create))
	g.PUT("/status", Handle(a.UpdateStatus))
	g.PUT("/:id", Handle(a.Update))
	g.DELETE("/:id", HandleNoResp(a.Delete))
}

// List 分页及按名称模糊查询供应商列表。
func (a *ModelProviderApi) List(ctx context.Context, req *request.ModelProviderListRequest) (response.PageResponse[response.ModelProviderResponse], error) {
	return a.srv.List(ctx, req)
}

// Get 查询单个供应商详情。
func (a *ModelProviderApi) Get(ctx context.Context, req *request.ModelProviderIDRequest) (*response.ModelProviderResponse, error) {
	return a.srv.Get(ctx, req.ID)
}

// Create 新增模型供应商。
func (a *ModelProviderApi) Create(ctx context.Context, req *request.ModelProviderRequest) (*response.ModelProviderResponse, error) {
	return a.srv.Create(ctx, req)
}

// Update 修改模型供应商配置。
func (a *ModelProviderApi) Update(ctx context.Context, req *request.ModelProviderRequest) (*response.ModelProviderResponse, error) {
	return a.srv.Update(ctx, req)
}

// UpdateStatus 启用或禁用指定模型供应商。
func (a *ModelProviderApi) UpdateStatus(ctx context.Context, req *response.StatusRequest) (*response.ModelProviderResponse, error) {
	return a.srv.UpdateStatus(ctx, req)
}

// Delete 删除模型供应商（直接返回 error）。
func (a *ModelProviderApi) Delete(ctx context.Context, req *request.ModelProviderIDRequest) error {
	return a.srv.Delete(ctx, req.ID)
}
