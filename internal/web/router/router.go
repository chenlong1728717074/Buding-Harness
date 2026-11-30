package router

import (
	"Buding-Harness/internal/web/api"

	"github.com/gin-gonic/gin"
)

// Register 统一挂载健康检查与各业务模块路由组。
func Register(r *gin.Engine) {
	r.GET("/healthz", api.HandleNoReq(api.Health))

	v1 := r.Group("/api/v1")
	api.NewSystemApi(v1)
}
