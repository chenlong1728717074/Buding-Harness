package web

import (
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
	"time"

	"github.com/gin-gonic/gin"
)

// Config 定义 HTTP Server 启动与优雅退出相关配置。
type Config struct {
	Addr              string        // 监听地址，默认 ":8080"
	Mode              string        // gin 运行模式：debug | release | test，默认 release
	ReadHeaderTimeout time.Duration // 读取请求头超时，防止慢连接攻击
	ReadTimeout       time.Duration // 完整请求读取超时
	WriteTimeout      time.Duration // 响应写入超时
	IdleTimeout       time.Duration // Keep-Alive 空闲连接超时
	ShutdownTimeout   time.Duration // 优雅退出等待在途请求完成的最长时间
	SkipLogPaths      []string      // 不输出访问日志的路径
}

// DefaultConfig 返回生产安全的默认 Server 配置。
func DefaultConfig() Config {
	return Config{
		Addr:              ":8080",
		Mode:              gin.ReleaseMode,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		ShutdownTimeout:   10 * time.Second,
		SkipLogPaths:      []string{"/healthz"},
	}
}

func (c Config) withDefaults() Config {
	def := DefaultConfig()
	if c.Addr == "" {
		c.Addr = def.Addr
	}
	if c.Mode == "" {
		c.Mode = def.Mode
	}
	if c.ReadHeaderTimeout <= 0 {
		c.ReadHeaderTimeout = def.ReadHeaderTimeout
	}
	if c.ReadTimeout <= 0 {
		c.ReadTimeout = def.ReadTimeout
	}
	if c.WriteTimeout <= 0 {
		c.WriteTimeout = def.WriteTimeout
	}
	if c.IdleTimeout <= 0 {
		c.IdleTimeout = def.IdleTimeout
	}
	if c.ShutdownTimeout <= 0 {
		c.ShutdownTimeout = def.ShutdownTimeout
	}
	return c
}

// Server 对 Gin Engine 和 http.Server 做薄封装，统一管理 slog 日志与优雅退出。
type Server struct {
	cfg        Config
	logger     *slog.Logger
	engine     *gin.Engine
	httpServer *http.Server
	onShutdown []func(context.Context) error
}

// NewServer 创建 Server 实例，并把 Gin 内部日志、访问日志、Recovery 与 net/http 错误日志统一接入 slog。
func NewServer(cfg Config, log *slog.Logger) *Server {

	cfg = cfg.withDefaults()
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
	)

	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           engine,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
	}

	return &Server{
		cfg:        cfg,
		logger:     log,
		engine:     engine,
		httpServer: httpSrv,
	}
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
		slog.Duration("timeout", s.cfg.ShutdownTimeout),
	)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), s.cfg.ShutdownTimeout)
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
