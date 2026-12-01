package main

import (
	"Buding-Harness/internal/config"
	"Buding-Harness/internal/store"
	"Buding-Harness/internal/web"
	"Buding-Harness/internal/web/router"
	"Buding-Harness/pkg/logger"
	"context"
	"flag"
	"log/slog"
	"os"
)

func main() {
	//加载配置 默认在config下
	configPath := flag.String("config", "configs/config.toml", "path to TOML config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("load config failed", slog.String("path", *configPath), slog.String("error", err.Error()))
		os.Exit(1)
	}

	//初始化日志
	log, _ := logger.Init(cfg.Log.ToLoggerConfig())

	if cfg.Database.Path == "" {
		cfg.Database.Path = config.Default().Database.Path
	}
	st, err := store.Open(cfg.Database.Path, log)
	if err != nil {
		log.Error("init store failed", slog.String("path", cfg.Database.Path), slog.String("error", err.Error()))
		os.Exit(1)
	}

	srv := web.NewServer(cfg.Server, log).
		RegisterRoutes(router.Register).
		OnShutdown(func(_ context.Context) error {
			if err := st.Close(); err != nil {
				return err
			}
			log.Info("sqlite store closed")
			return nil
		})

	if err := srv.RunWithSignals(); err != nil {
		log.Error("server exited with error", slog.String("error", err.Error()))
		os.Exit(1)
	}
}
