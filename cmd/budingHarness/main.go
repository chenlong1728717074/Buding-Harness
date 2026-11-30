package main

import (
	"Buding-Harness/internal/web"
	"Buding-Harness/internal/web/router"
	"Buding-Harness/pkg/logger"
	"context"
	"log/slog"
	"os"

	"github.com/gin-gonic/gin"
)

func main() {
	log, _ := logger.Init(logger.Config{
		Level:     "info",
		Format:    "text", // 生产环境可切换为 "json"
		AddSource: false,
	})
	
	cfg := web.DefaultConfig()
	cfg.Addr = ":8080"
	cfg.Mode = gin.ReleaseMode

	srv := web.NewServer(cfg, log).
		RegisterRoutes(router.Register).
		OnShutdown(func(_ context.Context) error {
			// 在这里释放其他资源，例如关闭 MCP Manager、数据库连接等
			slog.Info("cleanup resources done")
			return nil
		})

	if err := srv.RunWithSignals(); err != nil {
		log.Error("server exited with error", slog.String("error", err.Error()))
		os.Exit(1)
	}
}
