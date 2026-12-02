package middleware

import (
	"Buding-Harness/internal/web/model/response"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
)

// LoggerConfig 定义 Gin 访问日志中间件的可选项。
type LoggerConfig struct {
	SkipPaths []string // 跳过记录访问日志的路径，例如 /healthz
}

// SlogLogger 使用 log/slog 记录每次 HTTP 请求的结构化访问日志。
func SlogLogger(logger *slog.Logger, cfgs ...LoggerConfig) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}

	skipSet := make(map[string]struct{})
	for _, cfg := range cfgs {
		for _, p := range cfg.SkipPaths {
			skipSet[p] = struct{}{}
		}
	}

	return func(c *gin.Context) {
		rawPath := c.Request.URL.Path
		if _, skip := skipSet[rawPath]; skip {
			c.Next()
			return
		}

		start := time.Now()
		rawQuery := c.Request.URL.RawQuery

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()
		route := c.FullPath()
		if route == "" {
			route = rawPath
		}

		level := slog.LevelInfo
		switch {
		case status >= http.StatusInternalServerError:
			level = slog.LevelError
		case status >= http.StatusBadRequest:
			level = slog.LevelWarn
		}

		attrs := []slog.Attr{
			slog.String("component", "gin"),
			slog.String("request_id", c.GetString(response.RequestIDKey)),
			slog.String("method", c.Request.Method),
			slog.String("path", rawPath),
			slog.String("route", route),
			slog.Int("status", status),
			slog.Duration("latency", latency),
			slog.Int("bytes", max(c.Writer.Size(), 0)),
			slog.String("client_ip", c.ClientIP()),
		}
		if rawQuery != "" {
			attrs = append(attrs, slog.String("query", rawQuery))
		}
		if len(c.Errors) > 0 {
			attrs = append(attrs, slog.String("errors", c.Errors.String()))
		}

		logger.LogAttrs(c.Request.Context(), level, "http request", attrs...)
	}
}

// SlogRecovery 捕获处理链路中的 panic，使用 log/slog 输出堆栈并返回统一 500 JSON。
// 保留对流式响应的保护：
//  1. http.ErrAbortHandler 交还给 net/http 静默中断连接（例如文件流传输到一半失败）；
//  2. 若响应已经开始写出（c.Writer.Written()），不再追加 JSON 污染流内容。
func SlogRecovery(logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}

	return func(c *gin.Context) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}

			if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(rec)
			}

			logger.ErrorContext(c.Request.Context(), "http panic recovered",
				slog.String("component", "gin"),
				slog.String("request_id", c.GetString(response.RequestIDKey)),
				slog.String("method", c.Request.Method),
				slog.String("path", c.Request.URL.Path),
				slog.Any("panic", rec),
				slog.String("stack", string(debug.Stack())),
			)

			if c.Writer.Written() {
				c.Abort()
				return
			}

			response.WriteError(c, response.Internal("internal server error", fmt.Errorf("panic: %v", rec)))
			c.Abort()
		}()

		c.Next()
	}
}
