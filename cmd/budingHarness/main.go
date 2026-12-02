package main

import (
	"Buding-Harness/internal/config"
	"Buding-Harness/internal/store"
	"Buding-Harness/internal/web"
	"Buding-Harness/internal/web/router"
	"Buding-Harness/pkg/logger"
	pkgmcp "Buding-Harness/pkg/mcp"
	"context"
	"flag"
	"log/slog"
	"os"
	"strings"
)

func main() {
	// 加载配置 默认在 configs 下
	configPath := flag.String("config", "configs/config.toml", "path to TOML config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("load config failed", slog.String("path", *configPath), slog.String("error", err.Error()))
		os.Exit(1)
	}

	// 初始化日志
	log, _ := logger.Init(cfg.Log.ToLoggerConfig())

	if strings.TrimSpace(cfg.Auth.Secret) == "" {
		log.Warn("auth.secret is empty; external api key generation is disabled until configured")
	}

	if cfg.Database.Path == "" {
		cfg.Database.Path = config.Default().Database.Path
	}
	st, err := store.Open(cfg.Database.Path, log)
	if err != nil {
		log.Error("init store failed", slog.String("path", cfg.Database.Path), slog.String("error", err.Error()))
		os.Exit(1)
	}

	// 启动时加载并连接已启用的 MCP Server（部分连接失败仅记录告警，不阻断服务启动）
	mcpMgr := pkgmcp.Global()
	if err := mcpMgr.LoadAndConnect(context.Background()); err != nil {
		log.Warn("load mcp servers finished with errors",
			slog.String("path", mcpMgr.ConfigPath()),
			slog.String("error", err.Error()),
		)
	}
	log.Info("mcp config loaded",
		slog.String("path", mcpMgr.ConfigPath()),
		slog.Int("count", len(mcpMgr.ListConfigs())),
	)

	srv := web.NewServer(cfg.Server, log).
		RegisterRoutes(router.Register(router.Deps{
			Store:      st,
			AuthSecret: cfg.Auth.Secret,
		})).
		OnShutdown(func(_ context.Context) error {
			if err := st.Close(); err != nil {
				return err
			}
			log.Info("sqlite store closed")
			return nil
		}).
		OnShutdown(func(_ context.Context) error {
			if err := mcpMgr.Close(); err != nil {
				return err
			}
			log.Info("mcp manager closed")
			return nil
		})

	if err := srv.RunWithSignals(); err != nil {
		log.Error("server exited with error", slog.String("error", err.Error()))
		os.Exit(1)
	}
}
