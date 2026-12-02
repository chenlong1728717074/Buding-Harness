package api

import (
	"Buding-Harness/internal/srv"
	"Buding-Harness/internal/web/model/request"
	"Buding-Harness/internal/web/model/response"
	"context"

	"github.com/gin-gonic/gin"
)

// APIKeyApi 提供外部访问 Key 的创建、删除与分页列表接口。
type APIKeyApi struct {
	srv *srv.APIKeyService
}

// NewAPIKeyApi 创建外部访问 Key 接口控制器并注册路由。
func NewAPIKeyApi(group *gin.RouterGroup, keySrv *srv.APIKeyService) *APIKeyApi {
	a := &APIKeyApi{srv: keySrv}
	a.Register(group)
	return a
}

// Register 挂载外部访问 Key 管理路由。
func (a *APIKeyApi) Register(g *gin.RouterGroup) {
	g.GET("", Handle(a.List))
	g.POST("", Handle(a.Create))
	g.DELETE("/:id", HandleNoResp(a.Delete))
}

// List 分页及按名称模糊查询外部访问 Key 列表。
func (a *APIKeyApi) List(ctx context.Context, req *request.APIKeyListRequest) (response.PageResponse[response.APIKeyResponse], error) {
	return a.srv.List(ctx, req)
}

// Create 生成并保存一条新的外部访问 Key（完整密钥仅在本次响应返回）。
func (a *APIKeyApi) Create(ctx context.Context, req *request.APIKeyCreateRequest) (*response.APIKeyCreateResponse, error) {
	return a.srv.Create(ctx, req)
}

// Delete 按 ID 删除指定的外部访问 Key（直接返回 error）。
func (a *APIKeyApi) Delete(ctx context.Context, req *request.APIKeyIDRequest) error {
	return a.srv.Delete(ctx, req.ID)
}
