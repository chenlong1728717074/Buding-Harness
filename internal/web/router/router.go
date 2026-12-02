package router

import (
	"Buding-Harness/internal/srv"
	"Buding-Harness/internal/store"
	"Buding-Harness/internal/web/api"
	pkgmcp "Buding-Harness/pkg/mcp"

	"github.com/gin-gonic/gin"
)

// Deps 封装路由注册所需的运行时依赖。
type Deps struct {
	Store      *store.Store
	AuthSecret string
}

// Register 返回挂载健康检查与各业务模块路由组的注册函数。
func Register(deps Deps) func(*gin.Engine) {
	return func(r *gin.Engine) {
		r.GET("/health", api.HandleNoReq(api.Health))

		v1 := r.Group("/api/v1")
		api.NewMcpApi(v1.Group("/mcp"), srv.NewMcpService(pkgmcp.Global()))
		if deps.Store != nil {
			api.NewAPIKeyApi(v1.Group("/keys"), srv.NewAPIKeyService(deps.Store.DB(), deps.AuthSecret))
		}
	}
}
