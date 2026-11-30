package router

import (
	"Buding-Harness/internal/config"
	"Buding-Harness/internal/web/api"

	"github.com/gin-gonic/gin"
)

// Register 统一挂载健康检查与各业务模块路由组。
func Register(cfg config.ServerConfig) func(r *gin.Engine) {
	return func(r *gin.Engine) {
		r.GET("/healthz", api.HandleNoReq(api.Health))

		v1 := r.Group("/api/v1")
		api.NewSystemApi(v1, cfg.DemoMode)
	}
}
