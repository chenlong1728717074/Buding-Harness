package middleware

import (
	"Buding-Harness/internal/web/model/response"
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/gin-gonic/gin"
)

// HeaderRequestID 是透传请求追踪 ID 的 HTTP Header 名称。
const HeaderRequestID = "X-Request-ID"

type requestIDCtxKey struct{}

// RequestIDFromContext 从标准 context.Context 中提取请求 ID。
func RequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(requestIDCtxKey{}).(string)
	return v
}

// RequestID 为每个请求注入唯一 request_id，并同步写入响应头与 Request.Context。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		reqID := strings.TrimSpace(c.GetHeader(HeaderRequestID))
		if reqID == "" {
			reqID = newRequestID()
		}

		c.Set(response.RequestIDKey, reqID)
		c.Writer.Header().Set(HeaderRequestID, reqID)

		ctx := context.WithValue(c.Request.Context(), requestIDCtxKey{}, reqID)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}

func newRequestID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
