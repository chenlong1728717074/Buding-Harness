package logger

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	colorRed    = "\033[31m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorBlue   = "\033[34m"
	colorGray   = "\033[90m"
	colorReset  = "\033[0m"

	timeLayout = "2006-01-02 15:04:05.000"
)

// Config 定义全局 slog 日志初始化配置。
type Config struct {
	Level     string    // debug | info | warn | error，默认 info
	Format    string    // text | json，默认 text
	AddSource bool      // json 模式下是否输出源码位置（text 模式默认展示短路径）
	NoColor   bool      // text 模式下是否关闭 ANSI 颜色（例如输出到文件时设为 true）
	Output    io.Writer // 输出目标，默认 os.Stdout
}

// DefaultConfig 返回默认日志配置。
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

	var handler slog.Handler
	if strings.EqualFold(strings.TrimSpace(cfg.Format), "json") {
		handler = slog.NewJSONHandler(out, &slog.HandlerOptions{
			Level:     levelVar,
			AddSource: cfg.AddSource,
		})
	} else {
		handler = newColorTextHandler(out, levelVar, !cfg.NoColor)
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
	h := w.logger.Handler()
	ctx := context.Background()
	if !h.Enabled(ctx, w.level) {
		return len(p), nil
	}
	for _, raw := range bytes.Split(p, []byte("\n")) {
		line := strings.TrimSpace(string(raw))
		if line == "" {
			continue
		}
		// pc 传 0，避免把桥接器自身的 logger.go 行号当成业务调用点
		rec := slog.NewRecord(time.Now(), w.level, line, 0)
		if w.component != "" {
			rec.AddAttrs(slog.String("component", w.component))
		}
		_ = h.Handle(ctx, rec)
	}
	return len(p), nil
}

// colorTextHandler 按 "2006-01-02 15:04:05.000 LEVEL dir/file.go:line : msg key=val" 格式输出彩色日志。
type colorTextHandler struct {
	out       io.Writer
	mu        *sync.Mutex
	level     slog.Leveler
	withColor bool
	attrs     []slog.Attr
	groups    []string
}

func newColorTextHandler(out io.Writer, level slog.Leveler, withColor bool) *colorTextHandler {
	return &colorTextHandler{
		out:       out,
		mu:        &sync.Mutex{},
		level:     level,
		withColor: withColor,
	}
}

func (h *colorTextHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level.Level()
}

func (h *colorTextHandler) Handle(_ context.Context, r slog.Record) error {
	var buf bytes.Buffer
	buf.Grow(128)

	// 1. 时间
	t := r.Time
	if t.IsZero() {
		t = time.Now()
	}
	buf.WriteString(t.Format(timeLayout))
	buf.WriteByte(' ')

	// 2. 带颜色的日志级别
	lvlText := strings.ToUpper(r.Level.String())
	if h.withColor {
		buf.WriteString(levelColor(r.Level))
		buf.WriteString(lvlText)
		buf.WriteString(colorReset)
	} else {
		buf.WriteString(lvlText)
	}

	// 3. 调用者短路径（dir/file.go:line）
	if caller := trimmedCaller(r.PC); caller != "" {
		buf.WriteByte(' ')
		if h.withColor {
			buf.WriteString(colorGray)
			buf.WriteString(caller)
			buf.WriteString(colorReset)
		} else {
			buf.WriteString(caller)
		}
	}

	// 4. 消息正文
	buf.WriteString(" : ")
	buf.WriteString(r.Message)

	// 5. 结构化字段
	prefix := strings.Join(h.groups, ".")
	for _, a := range h.attrs {
		h.appendAttr(&buf, prefix, a)
	}
	r.Attrs(func(a slog.Attr) bool {
		h.appendAttr(&buf, prefix, a)
		return true
	})

	buf.WriteByte('\n')

	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := h.out.Write(buf.Bytes())
	return err
}

func (h *colorTextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	cloned := *h
	cloned.attrs = make([]slog.Attr, len(h.attrs)+len(attrs))
	copy(cloned.attrs, h.attrs)
	copy(cloned.attrs[len(h.attrs):], attrs)
	return &cloned
}

func (h *colorTextHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	cloned := *h
	cloned.groups = make([]string, len(h.groups)+1)
	copy(cloned.groups, h.groups)
	cloned.groups[len(h.groups)] = name
	return &cloned
}

func (h *colorTextHandler) appendAttr(buf *bytes.Buffer, prefix string, a slog.Attr) {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return
	}

	key := a.Key
	if prefix != "" && key != "" {
		key = prefix + "." + key
	}

	if a.Value.Kind() == slog.KindGroup {
		attrs := a.Value.Group()
		if len(attrs) == 0 {
			return
		}
		for _, ga := range attrs {
			h.appendAttr(buf, key, ga)
		}
		return
	}

	buf.WriteByte(' ')
	if h.withColor {
		buf.WriteString(colorGray)
		buf.WriteString(key)
		buf.WriteByte('=')
		buf.WriteString(colorReset)
	} else {
		buf.WriteString(key)
		buf.WriteByte('=')
	}
	buf.WriteString(formatValue(a.Value))
}

func formatValue(v slog.Value) string {
	switch v.Kind() {
	case slog.KindString:
		s := v.String()
		if strings.ContainsAny(s, " \t\n\"") {
			return strconv.Quote(s)
		}
		return s
	case slog.KindTime:
		return v.Time().Format(timeLayout)
	case slog.KindDuration:
		return v.Duration().String()
	default:
		return fmt.Sprint(v.Any())
	}
}

func levelColor(level slog.Level) string {
	switch {
	case level < slog.LevelInfo:
		return colorGreen
	case level < slog.LevelWarn:
		return colorBlue
	case level < slog.LevelError:
		return colorYellow
	default:
		return colorRed
	}
}

func trimmedCaller(pc uintptr) string {
	if pc == 0 {
		return ""
	}
	frame, _ := runtime.CallersFrames([]uintptr{pc}).Next()
	if frame.File == "" {
		return ""
	}
	dir := filepath.Base(filepath.Dir(frame.File))
	file := filepath.Base(frame.File)
	return fmt.Sprintf("%s/%s:%d", dir, file, frame.Line)
}
