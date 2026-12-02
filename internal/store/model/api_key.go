package model

import "time"

// APIKey 对应 api_keys 表，记录外部访问密钥的元数据、生效时间窗与最近使用记录。
type APIKey struct {
	ID         string     `gorm:"primaryKey;size:64"`           // hex(rand_id)，与 Key 载荷内随机串一致
	Name       string     `gorm:"size:128;not null;default:''"` // 备注名，如 "手机端"、"公司电脑"
	KeyPrefix  string     `gorm:"size:32;not null;default:''"`  // 展示用前缀（如 "bh_9xK2mA..."）
	StartAt    int64      `gorm:"not null;default:0;index"`     // 生效时间（Unix 秒，0 表示立即生效）
	EndAt      int64      `gorm:"not null;default:0;index"`     // 失效时间（Unix 秒，0 表示永不过期）
	Enabled    bool       `gorm:"not null;default:true;index"`  // 是否启用
	LastUsedAt *time.Time ``                                    // 最近使用时间
	LastUsedIP string     `gorm:"size:64;not null;default:''"`  // 最近访问来源 IP
	CreatedAt  time.Time  `gorm:"not null"`
	UpdatedAt  time.Time  `gorm:"not null"`
}

func (APIKey) TableName() string {
	return "api_keys"
}
