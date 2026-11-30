package web

import (
	"Buding-Harness/internal/config"
	"Buding-Harness/internal/web/middleware"
	"Buding-Harness/pkg/logger"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"
)

// Server 对 Gin Engine 和 http.Server 做薄封装，
// 统一管理 slog 日志、公共中间件、超时豁免与优雅退出。
type Server struct {
	cfg        config.ServerConfig
	logger     *slog.Logger
	engine     *gin.Engine
	httpServer *http.Server
	onShutdown []func(context.Context) error
}

// NewServer 创建 Server 实例，并把 Gin 内部日志、访问日志、Recovery 与 net/http 错误日志统一接入 slog。
func NewServer(cfg config.ServerConfig, log *slog.Logger) *Server {
	cfg = fillDefaults(cfg)
	if log == nil {
		log = slog.Default()
	}

	gin.SetMode(cfg.Mode)
	gin.DefaultWriter = logger.NewWriter(log, slog.LevelInfo, "gin-internal")
	gin.DefaultErrorWriter = logger.NewWriter(log, slog.LevelError, "gin-internal")

	engine := gin.New()
	engine.Use(
		middleware.RequestID(),
		middleware.SlogLogger(log, middleware.LoggerConfig{SkipPaths: cfg.SkipLogPaths}),
		middleware.SlogRecovery(log),
		middleware.CORS(cfg.CORSAllowOrigin),
	)
	if cfg.RequestTimeout.Duration > 0 {
		engine.Use(middleware.RequestTimeout(cfg.RequestTimeout.Duration, cfg.TimeoutSkipPrefixes...))
	}

	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           engine,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout.Duration,
		ReadTimeout:       cfg.ReadTimeout.Duration,
		WriteTimeout:      cfg.WriteTimeout.Duration,
		IdleTimeout:       cfg.IdleTimeout.Duration,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
	}

	return &Server{
		cfg:        cfg,
		logger:     log,
		engine:     engine,
		httpServer: httpSrv,
	}
}

func fillDefaults(cfg config.ServerConfig) config.ServerConfig {
	def := config.Default().Server
	if cfg.Addr == "" {
		cfg.Addr = def.Addr
	}
	if cfg.Mode == "" {
		cfg.Mode = def.Mode
	}
	if cfg.ReadHeaderTimeout.Duration <= 0 {
		cfg.ReadHeaderTimeout = def.ReadHeaderTimeout
	}
	if cfg.ReadTimeout.Duration <= 0 {
		cfg.ReadTimeout = def.ReadTimeout
	}
	if cfg.WriteTimeout.Duration <= 0 {
		cfg.WriteTimeout = def.WriteTimeout
	}
	if cfg.IdleTimeout.Duration <= 0 {
		cfg.IdleTimeout = def.IdleTimeout
	}
	if cfg.ShutdownTimeout.Duration <= 0 {
		cfg.ShutdownTimeout = def.ShutdownTimeout
	}
	return cfg
}

// Engine 返回底层 *gin.Engine，保留原生路由与第三方 Gin 中间件生态能力。
func (s *Server) Engine() *gin.Engine {
	return s.engine
}

// RegisterRoutes 注册业务路由。
func (s *Server) RegisterRoutes(register func(r *gin.Engine)) *Server {
	if register != nil {
		register(s.engine)
	}
	return s
}

// OnShutdown 注册优雅退出时的资源清理钩子（如关闭 MCP Manager、数据库连接等），按注册逆序（LIFO）执行。
func (s *Server) OnShutdown(fn func(context.Context) error) *Server {
	if fn != nil {
		s.onShutdown = append(s.onShutdown, fn)
	}
	return s
}

// Run 启动 HTTP 服务并阻塞直到 ctx 取消或监听失败；ctx 取消后自动执行优雅退出与清理钩子。
func (s *Server) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.cfg.Addr, err)
	}

	errCh := make(chan error, 1)
	go func() {
		s.logger.Info("http server started",
			slog.String("addr", ln.Addr().String()),
			slog.String("mode", s.cfg.Mode),
		)
		if serveErr := s.httpServer.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
		close(errCh)
	}()

	select {
	case serveErr := <-errCh:
		if serveErr != nil {
			return fmt.Errorf("http server failed: %w", serveErr)
		}
		return nil
	case <-ctx.Done():
		return s.shutdown()
	}
}

// RunWithSignals 监听 SIGINT / SIGTERM 信号运行服务并触发优雅退出。
func (s *Server) RunWithSignals() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return s.Run(ctx)
}

func (s *Server) shutdown() error {
	s.logger.Info("http server shutting down",
		slog.Duration("timeout", s.cfg.ShutdownTimeout.Duration),
	)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), s.cfg.ShutdownTimeout.Duration)
	defer cancel()

	var errs []error
	if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
		s.logger.Error("http server graceful shutdown failed", slog.String("error", err.Error()))
		errs = append(errs, fmt.Errorf("http shutdown: %w", err))
	}

	// 按 LIFO 逆序执行资源清理钩子，确保后初始化的依赖先释放
	for i := len(s.onShutdown) - 1; i >= 0; i-- {
		if err := s.onShutdown[i](shutdownCtx); err != nil {
			s.logger.Error("shutdown hook failed", slog.String("error", err.Error()))
			errs = append(errs, err)
		}
	}

	if len(errs) == 0 {
		s.logger.Info("http server stopped cleanly")
	}
	return errors.Join(errs...)
}
