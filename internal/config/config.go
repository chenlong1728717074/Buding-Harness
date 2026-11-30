package config

import (
	"Buding-Harness/pkg/logger"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Duration 封装 time.Duration，支持在 TOML 中直接写 "10s" / "500ms" / "2m" 等人类可读时长。
type Duration struct {
	time.Duration
}

func (d *Duration) UnmarshalText(text []byte) error {
	raw := strings.TrimSpace(string(text))
	if raw == "" {
		d.Duration = 0
		return nil
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", raw, err)
	}
	d.Duration = parsed
	return nil
}

func (d Duration) MarshalText() ([]byte, error) {
	return []byte(d.Duration.String()), nil
}

// Config 为应用根配置结构。
type Config struct {
	Server ServerConfig `toml:"server"`
	Log    LogConfig    `toml:"log"`
}

// ServerConfig 定义 HTTP Server、中间件与优雅退出配置。
type ServerConfig struct {
	Addr                string   `toml:"addr"`
	Mode                string   `toml:"mode"`
	ReadHeaderTimeout   Duration `toml:"read_header_timeout"`
	ReadTimeout         Duration `toml:"read_timeout"`
	WriteTimeout        Duration `toml:"write_timeout"`
	IdleTimeout         Duration `toml:"idle_timeout"`
	ShutdownTimeout     Duration `toml:"shutdown_timeout"`
	RequestTimeout      Duration `toml:"request_timeout"`
	TimeoutSkipPrefixes []string `toml:"timeout_skip_prefixes"`
	SkipLogPaths        []string `toml:"skip_log_paths"`
	CORSAllowOrigin     string   `toml:"cors_allow_origin"`
	DemoMode            bool     `toml:"demo_mode"`
}

// LogConfig 定义全局 slog 日志配置。
type LogConfig struct {
	Level     string `toml:"level"`
	Format    string `toml:"format"`
	AddSource bool   `toml:"add_source"`
}

// ToLoggerConfig 转换为 pkg/logger.Config。
func (c LogConfig) ToLoggerConfig() logger.Config {
	return logger.Config{
		Level:     c.Level,
		Format:    c.Format,
		AddSource: c.AddSource,
	}
}

// Default 返回开箱即用的默认配置，即使未提供配置文件也可直接启动。
func Default() Config {
	return Config{
		Server: ServerConfig{
			Addr:                ":8080",
			Mode:                "release",
			ReadHeaderTimeout:   Duration{5 * time.Second},
			ReadTimeout:         Duration{15 * time.Second},
			WriteTimeout:        Duration{30 * time.Second},
			IdleTimeout:         Duration{60 * time.Second},
			ShutdownTimeout:     Duration{10 * time.Second},
			RequestTimeout:      Duration{30 * time.Second},
			TimeoutSkipPrefixes: []string{"/api/v1/stream", "/api/v1/ws"},
			SkipLogPaths:        []string{"/healthz"},
			CORSAllowOrigin:     "*",
			DemoMode:            false,
		},
		Log: LogConfig{
			Level:     "info",
			Format:    "text",
			AddSource: false,
		},
	}
}

// Load 从 TOML 文件加载配置（先填充默认值，再覆盖文件配置，最后应用常用环境变量覆盖）。
// 当 path 为空或文件不存在且 allowMissing 为 true 时，直接使用默认配置。
func Load(path string) (Config, error) {
	cfg := Default()

	if strings.TrimSpace(path) != "" {
		if _, err := toml.DecodeFile(path, &cfg); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return Config{}, fmt.Errorf("decode toml config %s: %w", path, err)
			}
		}
	}

	applyEnvOverrides(&cfg)
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate 校验关键配置项的合法性。
func (c Config) Validate() error {
	if strings.TrimSpace(c.Server.Addr) == "" {
		return errors.New("server.addr cannot be empty")
	}
	if c.Server.ShutdownTimeout.Duration <= 0 {
		return errors.New("server.shutdown_timeout must be greater than 0")
	}
	return nil
}

func applyEnvOverrides(cfg *Config) {
	if v := strings.TrimSpace(os.Getenv("SERVER_ADDR")); v != "" {
		cfg.Server.Addr = v
	}
	if v := strings.TrimSpace(os.Getenv("GIN_MODE")); v != "" {
		cfg.Server.Mode = v
	}
	if v := strings.TrimSpace(os.Getenv("LOG_LEVEL")); v != "" {
		cfg.Log.Level = v
	}
	if v := strings.TrimSpace(os.Getenv("LOG_FORMAT")); v != "" {
		cfg.Log.Format = v
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "demo") {
		cfg.Server.DemoMode = true
	}
}
