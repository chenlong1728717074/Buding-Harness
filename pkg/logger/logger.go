package logger

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
)

// Config 定义全局 slog 日志初始化配置。
type Config struct {
	Level     string    // debug | info | warn | error，默认 info
	Format    string    // text | json，默认 text
	AddSource bool      // 是否输出源码文件路径与行号
	Output    io.Writer // 输出目标，默认 os.Stdout
}

// DefaultConfig 返回开发阶段友好的默认日志配置。
func DefaultConfig() Config {
	return Config{
		Level:     "info",
		Format:    "text",
		AddSource: false,
		Output:    os.Stdout,
	}
}

// Init 初始化 slog.Logger 并设置为进程默认 logger，
// 同时返回可动态调整日志级别的 LevelVar。
func Init(cfg Config) (*slog.Logger, *slog.LevelVar) {
	levelVar := new(slog.LevelVar)
	levelVar.Set(ParseLevel(cfg.Level))

	out := cfg.Output
	if out == nil {
		out = os.Stdout
	}

	opts := &slog.HandlerOptions{
		Level:     levelVar,
		AddSource: cfg.AddSource,
	}

	var handler slog.Handler
	if strings.EqualFold(strings.TrimSpace(cfg.Format), "json") {
		handler = slog.NewJSONHandler(out, opts)
	} else {
		handler = slog.NewTextHandler(out, opts)
	}

	l := slog.New(handler)
	slog.SetDefault(l)
	return l, levelVar
}

// ParseLevel 将字符串日志级别解析为 slog.Level。
func ParseLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// NewWriter 将 io.Writer 桥接到 slog，用于接管 gin.DefaultWriter 等第三方输出。
func NewWriter(l *slog.Logger, level slog.Level, component string) io.Writer {
	if l == nil {
		l = slog.Default()
	}
	return &slogWriter{
		logger:    l,
		level:     level,
		component: component,
	}
}

type slogWriter struct {
	logger    *slog.Logger
	level     slog.Level
	component string
}

func (w *slogWriter) Write(p []byte) (int, error) {
	for _, raw := range bytes.Split(p, []byte("\n")) {
		line := strings.TrimSpace(string(raw))
		if line == "" {
			continue
		}
		if w.component != "" {
			w.logger.Log(context.Background(), w.level, line, slog.String("component", w.component))
		} else {
			w.logger.Log(context.Background(), w.level, line)
		}
	}
	return len(p), nil
}
