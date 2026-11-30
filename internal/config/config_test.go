package config_test

import (
	"Buding-Harness/internal/config"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadTOMLConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	content := `
[server]
addr = ":9090"
mode = "debug"
shutdown_timeout = "15s"
request_timeout = "45s"

[log]
level = "debug"
format = "text"
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load config failed: %v", err)
	}

	if cfg.Server.Addr != ":9090" || cfg.Server.Mode != "debug" {
		t.Fatalf("unexpected server config: %+v", cfg.Server)
	}
	if cfg.Server.ShutdownTimeout.Duration != 15*time.Second || cfg.Server.RequestTimeout.Duration != 45*time.Second {
		t.Fatalf("unexpected durations: shutdown=%v request=%v", cfg.Server.ShutdownTimeout.Duration, cfg.Server.RequestTimeout.Duration)
	}
	if cfg.Log.Level != "debug" || cfg.Log.Format != "text" {
		t.Fatalf("unexpected log config: %+v", cfg.Log)
	}
}
