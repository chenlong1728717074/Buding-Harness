package model

import "time"

// Session 保存会话元信息、当前状态、最新 seq 游标与最新压缩锚点。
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
