package model

import "time"

// Agent 对应 agents 表，定义不同岗位智能体（如主管家、开发、运维）的提示词、模型、能力权限与派发规则。
type Agent struct {
	ID            string    `gorm:"primaryKey;size:64"`              // 如 main / dev / ops
	Name          string    `gorm:"size:128;not null;default:''"`    // 展示名称
	Description   string    `gorm:"type:text;not null;default:''"`   // 岗位职责描述，供主智能体派发匹配
	SystemPrompt  string    `gorm:"type:text;not null;default:''"`   // 角色系统提示词
	ModelID       string    `gorm:"size:64;not null;default:'';index"` // 关联 models.id（留空使用全局默认模型）
	SkillsJSON    string    `gorm:"type:text;not null;default:'[]'"` // 允许挂载的 Skills 白名单 JSON 数组
	McpsJSON      string    `gorm:"type:text;not null;default:'[]'"` // 允许挂载的 MCP Server 名称白名单 JSON 数组
	ToolsJSON     string    `gorm:"type:text;not null;default:'[]'"` // 允许使用的内置工具白名单 JSON 数组
	SubAgentsJSON string    `gorm:"type:text;not null;default:'[]'"` // 允许派发的子智能体 ID 白名单（["*"] 表示全部）
	MaxSteps      int       `gorm:"not null;default:20"`             // 单次任务最大循环步数
	MaxDepth      int       `gorm:"not null;default:1"`              // 最大子代理派发深度（配合 sessions.depth）
	Enabled       bool      `gorm:"not null;default:true;index"`     // 是否启用
	CreatedAt     time.Time `gorm:"not null"`
	UpdatedAt     time.Time `gorm:"not null"`
}

func (Agent) TableName() string {
	return "agents"
}
