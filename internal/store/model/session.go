package model

import "time"

// Session 保存会话元信息、所属智能体、父子派发关系、当前状态、最新 seq 游标与最新压缩锚点。
type Session struct {
	ID                  string    `gorm:"primaryKey;size:64"`
	AgentID             string    `gorm:"size:64;not null;default:'main';index"` // 执行该会话的智能体 ID
	ParentSessionID     string    `gorm:"size:64;not null;default:'';index"`     // 父会话 ID（主会话为空，子代理填父会话 ID）
	Depth               int       `gorm:"not null;default:0"`                    // 派发深度（主会话 0，子代理 1）
	Title               string    `gorm:"size:255;not null;default:''"`
	ModelID             string    `gorm:"size:64;not null;default:'';index"`     // 关联 models.id（留空使用智能体或全局默认模型）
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
