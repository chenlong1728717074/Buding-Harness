package api

import (
	"Buding-Harness/internal/srv"
	"Buding-Harness/internal/web/model/request"
	"Buding-Harness/internal/web/model/response"
	"context"

	"github.com/gin-gonic/gin"
)

// LLMModelApi 提供模型的增删改查、启停状态与全局默认切换接口。
type LLMModelApi struct {
	srv *srv.LLMModelService
}

// NewLLMModelApi 创建模型接口控制器并注册路由。
func NewLLMModelApi(group *gin.RouterGroup, modelSrv *srv.LLMModelService) *LLMModelApi {
	a := &LLMModelApi{srv: modelSrv}
	a.Register(group)
	return a
}

// Register 挂载模型管理路由。
func (a *LLMModelApi) Register(g *gin.RouterGroup) {
	g.GET("", Handle(a.List))
	g.GET("/:id", Handle(a.Get))
	g.POST("", Handle(a.Create))
	g.PUT("/status", Handle(a.UpdateStatus))
	g.PUT("/:id/default", Handle(a.SetDefault))
	g.PUT("/:id", Handle(a.Update))
	g.DELETE("/:id", HandleNoResp(a.Delete))
}

// List 分页、按供应商或名称模糊查询模型列表。
func (a *LLMModelApi) List(ctx context.Context, req *request.LLMModelListRequest) (response.PageResponse[response.LLMModelResponse], error) {
	return a.srv.List(ctx, req)
}

// Get 查询单个模型详情。
func (a *LLMModelApi) Get(ctx context.Context, req *request.LLMModelIDRequest) (*response.LLMModelResponse, error) {
	return a.srv.Get(ctx, req.ID)
}

// Create 新增模型配置。
func (a *LLMModelApi) Create(ctx context.Context, req *request.LLMModelRequest) (*response.LLMModelResponse, error) {
	return a.srv.Create(ctx, req)
}

// Update 修改模型配置。
func (a *LLMModelApi) Update(ctx context.Context, req *request.LLMModelRequest) (*response.LLMModelResponse, error) {
	return a.srv.Update(ctx, req)
}

// UpdateStatus 启用或禁用指定模型。
func (a *LLMModelApi) UpdateStatus(ctx context.Context, req *response.StatusRequest) (*response.LLMModelResponse, error) {
	return a.srv.UpdateStatus(ctx, req)
}

// SetDefault 将指定模型设为全局默认模型。
func (a *LLMModelApi) SetDefault(ctx context.Context, req *request.LLMModelIDRequest) (*response.LLMModelResponse, error) {
	return a.srv.SetDefault(ctx, req.ID)
}

// Delete 删除模型（直接返回 error）。
func (a *LLMModelApi) Delete(ctx context.Context, req *request.LLMModelIDRequest) error {
	return a.srv.Delete(ctx, req.ID)
}
