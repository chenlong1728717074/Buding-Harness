package web_test

import (
	"Buding-Harness/internal/web"
	"Buding-Harness/internal/web/router"
	"Buding-Harness/pkg/logger"
	"bytes"
	"context"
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

	cfg := web.DefaultConfig()
	cfg.Addr = "127.0.0.1:0" // 使用系统随机空闲端口避免冲突
	cfg.Mode = gin.TestMode
	cfg.ShutdownTimeout = 2 * time.Second

	var hookOrder []string
	srv := web.NewServer(cfg, log).
		RegisterRoutes(router.Register).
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

	// 验证清理钩子按 LIFO 逆序执行
	if !slices.Equal(hookOrder, []string{"second", "first"}) {
		t.Fatalf("expected LIFO hook order [second first], got %v", hookOrder)
	}

	// 验证启动与退出日志均以统一 slog JSON 格式输出
	logs := logBuf.String()
	if !strings.Contains(logs, `"msg":"http server started"`) || !strings.Contains(logs, `"msg":"http server stopped cleanly"`) {
		t.Fatalf("expected slog lifecycle logs, got: %s", logs)
	}
}
