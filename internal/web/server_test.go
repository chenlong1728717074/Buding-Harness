package web_test

import (
	"Buding-Harness/internal/config"
	"Buding-Harness/internal/web"
	"Buding-Harness/internal/web/router"
	"Buding-Harness/pkg/logger"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestServerGracefulShutdownAndSlogOutput(t *testing.T) {
	var logBuf bytes.Buffer
	log, _ := logger.Init(logger.Config{
		Level:  "info",
		Format: "json",
		Output: &logBuf,
	})

	cfg := config.Default().Server
	cfg.Addr = "127.0.0.1:0"
	cfg.Mode = gin.TestMode
	cfg.ShutdownTimeout = config.Duration{Duration: 2 * time.Second}

	var hookOrder []string
	srv := web.NewServer(cfg, log).
		RegisterRoutes(router.Register(cfg)).
		OnShutdown(func(_ context.Context) error {
			hookOrder = append(hookOrder, "first")
			return nil
		}).
		OnShutdown(func(_ context.Context) error {
			hookOrder = append(hookOrder, "second")
			return nil
		})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- srv.Run(ctx)
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("expected clean shutdown, got error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server shutdown timed out")
	}

	if !slices.Equal(hookOrder, []string{"second", "first"}) {
		t.Fatalf("expected LIFO hook order [second first], got %v", hookOrder)
	}

	logs := logBuf.String()
	if !strings.Contains(logs, `"msg":"http server started"`) || !strings.Contains(logs, `"msg":"http server stopped cleanly"`) {
		t.Fatalf("expected slog lifecycle logs, got: %s", logs)
	}
}

func TestSlogRecoveryStreamSafety(t *testing.T) {
	var logBuf bytes.Buffer
	log, _ := logger.Init(logger.Config{
		Level:  "info",
		Format: "json",
		Output: &logBuf,
	})

	cfg := config.Default().Server
	cfg.Mode = gin.TestMode
	srv := web.NewServer(cfg, log)

	srv.Engine().GET("/panic-after-write", func(c *gin.Context) {
		_, _ = c.Writer.WriteString("partial-stream-chunk")
		panic("boom after write")
	})

	req := httptest.NewRequest(http.MethodGet, "/panic-after-write", nil)
	w := httptest.NewRecorder()
	srv.Engine().ServeHTTP(w, req)

	// 已写出流内容后发生 panic，不应追加 JSON 污染流
	if w.Body.String() != "partial-stream-chunk" {
		t.Fatalf("expected clean partial stream body without trailing JSON, got: %q", w.Body.String())
	}
	if !strings.Contains(logBuf.String(), `"msg":"http panic recovered"`) {
		t.Fatalf("expected panic recovery slog entry, got: %s", logBuf.String())
	}
}
