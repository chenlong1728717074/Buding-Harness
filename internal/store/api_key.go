package store

import (
	"Buding-Harness/internal/store/model"
	"context"
	"strings"
	"time"

	"gorm.io/gorm"
)

// APIKeyStore 封装 api_keys 表的全部数据库操作。
type APIKeyStore struct {
	db *gorm.DB
}

// NewAPIKeyStore 创建 APIKeyStore 实例。
func NewAPIKeyStore(db *gorm.DB) *APIKeyStore {
	return &APIKeyStore{db: db}
}

// List 按名称模糊过滤并分页查询外部访问 Key（按创建时间倒序）。
func (s *APIKeyStore) List(ctx context.Context, keyword string, page, pageSize int) ([]model.APIKey, int64, error) {
	query := s.db.WithContext(ctx).Model(&model.APIKey{})
	if kw := strings.ToLower(strings.TrimSpace(keyword)); kw != "" {
		query = query.Where("LOWER(name) LIKE ?", "%"+kw+"%")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []model.APIKey
	if err := query.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// GetByID 按主键 ID 查询单条外部访问 Key。
func (s *APIKeyStore) GetByID(ctx context.Context, id string) (*model.APIKey, error) {
	var rec model.APIKey
	if err := s.db.WithContext(ctx).First(&rec, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

// Create 插入一条新的外部访问 Key 记录。
func (s *APIKeyStore) Create(ctx context.Context, rec *model.APIKey) error {
	return s.db.WithContext(ctx).Create(rec).Error
}

// Delete 按主键 ID 删除外部访问 Key，返回受影响行数。
func (s *APIKeyStore) Delete(ctx context.Context, id string) (int64, error) {
	res := s.db.WithContext(ctx).Delete(&model.APIKey{}, "id = ?", id)
	return res.RowsAffected, res.Error
}

// UpdateLastUsed 更新指定 Key 的最近使用时间与来源 IP。
func (s *APIKeyStore) UpdateLastUsed(ctx context.Context, id string, usedAt time.Time, ip string) error {
	return s.db.WithContext(ctx).Model(&model.APIKey{}).Where("id = ?", id).Updates(map[string]any{
		"last_used_at": usedAt,
		"last_used_ip": ip,
	}).Error
}
