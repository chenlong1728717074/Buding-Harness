package main

import (
	"Buding-Harness/internal/config"
	"Buding-Harness/internal/web"
	"Buding-Harness/internal/web/router"
	"Buding-Harness/pkg/logger"
	"context"
	"flag"
	"log/slog"
	"os"
)

func main() {
	configPath := flag.String("config", "configs/config.toml", "path to TOML config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("load config failed", slog.String("path", *configPath), slog.String("error", err.Error()))
		os.Exit(1)
	}

	log, _ := logger.Init(cfg.Log.ToLoggerConfig())

	srv := web.NewServer(cfg.Server, log).
		RegisterRoutes(router.Register(cfg.Server)).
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
