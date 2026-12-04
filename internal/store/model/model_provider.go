package model

import "time"

// ModelProvider 对应 model_providers 表，记录大模型供应商的协议类型、接口地址与密钥配置。
type ModelProvider struct {
	ID        string    `gorm:"primaryKey;size:64"`                   // 如 deepseek / openai / ollama 或 prv_xxx
	Name      string    `gorm:"size:128;not null;default:''"`         // 展示名称，如 "DeepSeek 官方"
	Protocol  string    `gorm:"size:32;not null;default:'openai'"`    // openai | anthropic | gemini
	BaseURL   string    `gorm:"size:512;not null;default:''"`         // 接口地址，如 https://api.deepseek.com/v1
	APIKey    string    `gorm:"type:text;not null;default:''"`        // 接口密钥（对外响应做脱敏处理）
	Enabled   bool      `gorm:"not null;default:true;index"`          // 是否启用
	CreatedAt time.Time `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
}

func (ModelProvider) TableName() string {
	return "model_providers"
}
