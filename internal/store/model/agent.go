package model

import "time"

// Agent 对应 agents 表，定义不同岗位智能体（如主管家、开发、运维）的提示词、模型与 Skills/工具权限。
type Agent struct {
	ID           string    `gorm:"primaryKey;size:64"`                   // 如 main / dev / ops
	Name         string    `gorm:"size:128;not null;default:''"`         // 展示名称
	Description  string    `gorm:"type:text;not null;default:''"`        // 岗位职责描述，供主智能体派发匹配
	SystemPrompt string    `gorm:"type:text;not null;default:''"`        // 角色系统提示词
	Model        string    `gorm:"size:128;not null;default:''"`         // 绑定模型（留空使用全局默认模型）
	SkillsJSON   string    `gorm:"type:text;not null;default:'[]'"`      // 允许挂载的 Skills 白名单 JSON 数组
	ToolsJSON    string    `gorm:"type:text;not null;default:'[]'"`      // 允许使用的内置工具 / MCP 规则 JSON 数组
	MaxSteps     int       `gorm:"not null;default:20"`                  // 单次任务最大循环步数
	Enabled      bool      `gorm:"not null;default:true;index"`          // 是否启用
	CreatedAt    time.Time `gorm:"not null"`
	UpdatedAt    time.Time `gorm:"not null"`
}

func (Agent) TableName() string {
	return "agents"
}
