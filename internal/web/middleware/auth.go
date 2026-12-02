package middleware

import (
	"Buding-Harness/internal/web/model/response"
	pkgauth "Buding-Harness/pkg/auth"
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	// ContextKeyAccessSource 标识当前请求来源："local"（本机回环直连）或 "external"（外部访问）。
	ContextKeyAccessSource = "access_source"
	// ContextKeyAPIKeyID 保存外部访问鉴权通过后的 API Key 主键 ID。
	ContextKeyAPIKeyID = "api_key_id"
)

// KeyVerifier 抽象外部访问密钥校验能力，便于中间件与业务服务解耦。
type KeyVerifier interface {
	Verify(ctx context.Context, rawKey, clientIP string) (*pkgauth.KeyClaims, error)
}

// IsLocalRequest 判断请求是否来自本机回环直连（127.0.0.1 / ::1）。
// 若请求携带反向代理转发头（X-Forwarded-For / X-Real-IP / Forwarded），
// 一律视为经过代理进入的外部访问，防止本机反代绕过鉴权。
func IsLocalRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if strings.TrimSpace(r.Header.Get("X-Forwarded-For")) != "" ||
		strings.TrimSpace(r.Header.Get("X-Real-IP")) != "" ||
		strings.TrimSpace(r.Header.Get("Forwarded")) != "" {
		return false
	}

	host := strings.TrimSpace(r.RemoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if idx := strings.IndexByte(host, '%'); idx >= 0 {
		host = host[:idx]
	}

	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	return addr.IsLoopback()
}

// Auth 区分本机访问与外部访问：
//   - 本机回环直连直接放行；
//   - 外部访问强制校验 Authorization: Bearer <key> 或 Query ?token=<key>（兼容原生 SSE）。
func Auth(verifier KeyVerifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodOptions {
			c.Next()
			return
		}

		if IsLocalRequest(c.Request) {
			c.Set(ContextKeyAccessSource, "local")
			c.Next()
			return
		}

		c.Set(ContextKeyAccessSource, "external")
		if verifier == nil {
			response.WriteError(c, response.Unauthorized("外部访问鉴权未初始化"))
			c.Abort()
			return
		}

		rawKey := extractToken(c)
		if rawKey == "" {
			response.WriteError(c, response.Unauthorized("外部访问需要提供访问密钥"))
			c.Abort()
			return
		}

		claims, err := verifier.Verify(c.Request.Context(), rawKey, c.ClientIP())
		if err != nil {
			response.WriteError(c, err)
			c.Abort()
			return
		}

		c.Set(ContextKeyAPIKeyID, claims.ID)
		c.Next()
	}
}

// LocalOnly 限制接口仅允许本机回环直连访问（如 /api/v1/keys 密钥管理接口）。
func LocalOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodOptions {
			c.Next()
			return
		}
		if !IsLocalRequest(c.Request) {
			response.WriteError(c, response.Forbidden("该接口仅允许本机访问"))
			c.Abort()
			return
		}
		c.Next()
	}
}

func extractToken(c *gin.Context) string {
	authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
	if len(authHeader) > 7 && strings.EqualFold(authHeader[:7], "Bearer ") {
		if token := strings.TrimSpace(authHeader[7:]); token != "" {
			return token
		}
	}
	return strings.TrimSpace(c.Query("token"))
}
