package logger_test

import (
	"Buding-Harness/pkg/logger"
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func TestColorTextFormat(t *testing.T) {
	var buf bytes.Buffer
	log, _ := logger.Init(logger.Config{
		Level:  "debug",
		Format: "text",
		Output: &buf,
	})

	log.With("service", "harness").Info("server started", slog.String("addr", ":8080"))

	out := buf.String()
	// 应包含蓝色 ANSI 序列、INFO、调用文件短路径、分隔符 " : "、消息与结构化字段
	if !strings.Contains(out, "\033[34mINFO\033[0m") {
		t.Fatalf("expected colored INFO level, got: %q", out)
	}
	if !strings.Contains(out, "logger/logger_test.go:") {
		t.Fatalf("expected trimmed caller path, got: %q", out)
	}
	if !strings.Contains(out, " : server started ") || !strings.Contains(out, "service=") || !strings.Contains(out, "addr=") {
		t.Fatalf("expected message and structured attrs, got: %q", out)
	}
}

func TestJSONFormat(t *testing.T) {
	var buf bytes.Buffer
	log, _ := logger.Init(logger.Config{
		Level:  "info",
		Format: "json",
		Output: &buf,
	})

	log.Warn("low disk", slog.Int("free_gb", 5))

	var payload map[string]any
	if err := json.Unmarshal(buf.Bytes(), &payload); err != nil {
		t.Fatalf("expected valid json log, got err=%v raw=%q", err, buf.String())
	}
	if payload["msg"] != "low disk" || payload["level"] != "WARN" {
		t.Fatalf("unexpected json payload: %+v", payload)
	}
}
