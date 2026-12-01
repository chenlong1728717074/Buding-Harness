package store

import "time"

// Session 对应 sessions 表，保存会话元信息、当前状态、最新 seq 游标与最新压缩锚点。
type Session struct {
	ID                  string    `gorm:"primaryKey;size:64"`
	Title               string    `gorm:"size:255;not null;default:''"`
	Model               string    `gorm:"size:128;not null;default:''"`
	WorkDir             string    `gorm:"size:512;not null;default:''"`
	Status              string    `gorm:"size:32;not null;default:'idle';index"` // idle | running | waiting_approval
	LastSeq             int64     `gorm:"not null;default:0"`
	LatestCompactionSeq int64     `gorm:"not null;default:0"`
	CreatedAt           time.Time `gorm:"not null"`
	UpdatedAt           time.Time `gorm:"not null"`
}

func (Session) TableName() string {
	return "sessions"
}

// Message 对应 messages 表，记录完整对话历史、思考过程、工具调用/结果与异步入队状态。
type Message struct {
	ID            int64     `gorm:"primaryKey;autoIncrement"`
	SessionID     string    `gorm:"size:64;not null;uniqueIndex:idx_messages_session_seq,priority:1;index:idx_messages_session_turn,priority:1"`
	Seq           int64     `gorm:"not null;uniqueIndex:idx_messages_session_seq,priority:2"` // 会话内严格递增，用于 SSE 游标与压缩锚点
	TurnID        string    `gorm:"size:64;not null;index:idx_messages_session_turn,priority:2"` // 归属轮次，用于回滚与保护 tool 配对
	Role          string    `gorm:"size:16;not null"`                                            // user | assistant | tool | system
	Content       string    `gorm:"type:text;not null;default:''"`
	Reasoning     string    `gorm:"type:text;not null;default:''"`
	ToolCallsJSON string    `gorm:"type:text;not null;default:''"` // role=assistant 时记录 []ToolCall JSON
	ToolCallID    string    `gorm:"size:128;not null;default:'';index"`
	ToolName      string    `gorm:"size:128;not null;default:''"`
	IsError       bool      `gorm:"not null;default:false"`
	RawOutputPath string    `gorm:"size:512;not null;default:''"` // 超大工具输出外置文件路径
	Tokens        int       `gorm:"not null;default:0"`
	Status        string    `gorm:"size:16;not null;default:'done';index"` // queued | streaming | done | aborted
	CreatedAt     time.Time `gorm:"not null"`
}

func (Message) TableName() string {
	return "messages"
}
