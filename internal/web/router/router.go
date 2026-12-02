package router

import (
	"Buding-Harness/internal/srv"
	"Buding-Harness/internal/web/api"
	pkgmcp "Buding-Harness/pkg/mcp"

	"github.com/gin-gonic/gin"
)

// Register 统一挂载健康检查与各业务模块路由组。
func Register(r *gin.Engine) {
	r.GET("/health", api.HandleNoReq(api.Health))

	v1 := r.Group("/api/v1")
	api.NewMcpApi(v1.Group("/mcp"), srv.NewMcpService(pkgmcp.Global()))
}
