package store

import (
	"Buding-Harness/internal/store/model"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const (
	defaultSlowThreshold = 200 * time.Millisecond
	DefaultMainAgentID   = "main"
)

// Store 封装 GORM + SQLite 实例，统一管理数据库连接与自动建表。
type Store struct {
	db     *gorm.DB
	logger *slog.Logger
}

// Open 初始化本地 SQLite 数据库（基于纯 Go ncruces/go-sqlite3/gormlite），
// 自动开启 WAL/busy_timeout/外键约束、接入统一 slog 日志，并迁移核心表结构。
func Open(path string, log *slog.Logger) (*Store, error) {
	if log == nil {
		log = slog.Default()
	}

	if err := ensureDBDir(path); err != nil {
		return nil, err
	}

	dsn := buildDSN(path)
	gormLog := gormlogger.NewSlogLogger(
		log.With(slog.String("component", "gorm")),
		gormlogger.Config{
			SlowThreshold:             defaultSlowThreshold,
			LogLevel:                  mapGormLogLevel(log),
			IgnoreRecordNotFoundError: true,
		},
	)

	db, err := gorm.Open(gormlite.Open(dsn), &gorm.Config{
		Logger:         gormLog,
		TranslateError: true,
	})
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get underlying sql.DB: %w", err)
	}
	// SQLite 单写者特性：限制最大打开连接数为 1，彻底避免高并发写时的 database is locked
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetConnMaxLifetime(0)

	if err := db.AutoMigrate(
		&model.ModelProvider{},
		&model.LLMModel{},
		&model.Agent{},
		&model.Session{},
		&model.Message{},
		&model.APIKey{},
	); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("auto migrate tables: %w", err)
	}

	if err := seedDefaultAgent(db); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("seed default main agent: %w", err)
	}

	log.Info("sqlite store initialized", slog.String("path", path))
	return &Store{
		db:     db,
		logger: log,
	}, nil
}

// seedDefaultAgent 确保内置的 main 主智能体存在，开箱即可发起对话与任务派发。
func seedDefaultAgent(db *gorm.DB) error {
	var existing model.Agent
	err := db.First(&existing, "id = ?", DefaultMainAgentID).Error
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	return db.Create(&model.Agent{
		ID:            DefaultMainAgentID,
		Name:          "主管家",
		Description:   "默认主智能体，负责日常对话、直接处理通用任务，并按需派发给专业子智能体协作完成。",
		SystemPrompt:  "你是 Buding-Harness 的个人主智能体，负责准确高效地完成用户任务，并在需要专业分工时调用子智能体协作。",
		SkillsJSON:    "[]",
		McpsJSON:      "[]",
		ToolsJSON:     "[]",
		SubAgentsJSON: `["*"]`,
		MaxSteps:      20,
		MaxDepth:      1,
		Enabled:       true,
	}).Error
}

// DB 返回底层 *gorm.DB 实例。
func (s *Store) DB() *gorm.DB {
	return s.db
}

// Close 关闭底层 SQLite 连接，供优雅退出钩子调用。
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func ensureDBDir(path string) error {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" || trimmed == ":memory:" || strings.HasPrefix(trimmed, "file:") {
		return nil
	}
	dir := filepath.Dir(trimmed)
	if dir == "." || dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create db directory %s: %w", dir, err)
	}
	return nil
}

func buildDSN(path string) string {
	trimmed := strings.TrimSpace(path)
	pragmas := "_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)"

	if trimmed == ":memory:" {
		return "file::memory:?cache=shared&" + pragmas
	}
	if strings.HasPrefix(trimmed, "file:") {
		if strings.Contains(trimmed, "?") {
			return trimmed + "&" + pragmas
		}
		return trimmed + "?" + pragmas
	}
	return "file:" + filepath.ToSlash(trimmed) + "?" + pragmas
}

func mapGormLogLevel(log *slog.Logger) gormlogger.LogLevel {
	ctx := context.Background()
	switch {
	case log.Enabled(ctx, slog.LevelDebug):
		return gormlogger.Info
	case log.Enabled(ctx, slog.LevelWarn):
		return gormlogger.Warn
	default:
		return gormlogger.Error
	}
}
