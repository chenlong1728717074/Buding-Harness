package router

import (
	"Buding-Harness/internal/web/api"

	"github.com/gin-gonic/gin"
)

// Register 统一注册 HTTP 路由。
func Register(r *gin.Engine) {
	r.GET("/healthz", api.HandleNoReq(api.Health))

	v1 := r.Group("/api/v1")
	{
		// 示例：POST /api/v1/echo/123?verbose=true  Header: X-Client-Token  Body: {"message":"hello"}
		v1.POST("/echo/:id", api.Handle(api.Echo))
	}
}
