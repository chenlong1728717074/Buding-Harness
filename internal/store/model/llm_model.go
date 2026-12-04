package model

import "time"

// LLMModel 对应 models 表，记录某个供应商下具体可用的模型及其能力参数。
type LLMModel struct {
	ID              string    `gorm:"primaryKey;size:64"`              // 唯一标识，如 mdl_xxx 或 deepseek-chat
	ProviderID      string    `gorm:"size:64;not null;index"`          // 关联 model_providers.id
	ModelName       string    `gorm:"size:128;not null;default:''"`    // 请求接口时实际传入的模型名
	DisplayName     string    `gorm:"size:128;not null;default:''"`    // 前端展示名（留空默认同 ModelName）
	ContextWindow   int       `gorm:"not null;default:128000"`         // 上下文窗口 token 数（供上下文压缩计算阈值）
	MaxOutputTokens int       `gorm:"not null;default:4096"`           // 单次最大输出 token 数
	SupportsTools   bool      `gorm:"not null;default:true"`           // 是否支持 Tool Calling
	SupportsVision  bool      `gorm:"not null;default:false"`          // 是否支持多模态图片输入
	IsDefault       bool      `gorm:"not null;default:false;index"`    // 是否为全局默认模型（全表最多 1 条）
	Enabled         bool      `gorm:"not null;default:true;index"`     // 是否启用
	CreatedAt       time.Time `gorm:"not null"`
	UpdatedAt       time.Time `gorm:"not null"`
}

func (LLMModel) TableName() string {
	return "models"
}
