package api

import (
	"Buding-Harness/internal/srv"
	"Buding-Harness/internal/web/model/request"
	"Buding-Harness/internal/web/model/response"
	"context"

	"github.com/gin-gonic/gin"
)

// SkillsApi 仅提供 Skills 列表查询接口。
type SkillsApi struct {
	srv *srv.SkillsService
}

// NewSkillsApi 创建 Skills 接口控制器并注册路由。
func NewSkillsApi(group *gin.RouterGroup, skillsSrv *srv.SkillsService) *SkillsApi {
	a := &SkillsApi{srv: skillsSrv}
	a.Register(group)
	return a
}

// Register 挂载 Skills 列表路由（只读）。
func (a *SkillsApi) Register(g *gin.RouterGroup) {
	g.GET("", Handle(a.List))
}

// List 分页及按名称模糊查询本地 Skills 列表。
func (a *SkillsApi) List(_ context.Context, req *request.SkillsListRequest) (response.PageResponse[response.SkillResponse], error) {
	return a.srv.List(req), nil
}
