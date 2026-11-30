package middleware

import (
	"Buding-Harness/internal/web/model"

	"github.com/gin-gonic/gin"
)

// DemoBlocker 用于演示环境阻断敏感写操作，enabled 在装配路由时确定，避免每次请求读环境变量。
func DemoBlocker(enabled bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if enabled {
			model.WriteError(c, model.Forbidden("演示环境禁止执行该操作"))
			c.Abort()
			return
		}
		c.Next()
	}
}
