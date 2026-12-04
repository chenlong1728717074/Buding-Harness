package store

import (
	"Buding-Harness/internal/store/model"
	"context"
	"strings"

	"gorm.io/gorm"
)

// ModelProviderStore 封装 model_providers 表的全部数据库操作。
type ModelProviderStore struct {
	db *gorm.DB
}

// NewModelProviderStore 创建 ModelProviderStore 实例。
func NewModelProviderStore(db *gorm.DB) *ModelProviderStore {
	return &ModelProviderStore{db: db}
}

// List 按名称或 ID 模糊过滤并分页查询供应商列表。
func (s *ModelProviderStore) List(ctx context.Context, keyword string, page, pageSize int) ([]model.ModelProvider, int64, error) {
	query := s.db.WithContext(ctx).Model(&model.ModelProvider{})
	if kw := strings.ToLower(strings.TrimSpace(keyword)); kw != "" {
		like := "%" + kw + "%"
		query = query.Where("LOWER(name) LIKE ? OR LOWER(id) LIKE ?", like, like)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []model.ModelProvider
	if err := query.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// GetByID 按主键 ID 查询单个供应商。
func (s *ModelProviderStore) GetByID(ctx context.Context, id string) (*model.ModelProvider, error) {
	var rec model.ModelProvider
	if err := s.db.WithContext(ctx).First(&rec, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

// Exists 判断指定供应商是否存在。
func (s *ModelProviderStore) Exists(ctx context.Context, id string) (bool, error) {
	var cnt int64
	if err := s.db.WithContext(ctx).Model(&model.ModelProvider{}).Where("id = ?", id).Count(&cnt).Error; err != nil {
		return false, err
	}
	return cnt > 0, nil
}

// ListNamesByIDs 批量查询供应商 ID 到展示名的映射。
func (s *ModelProviderStore) ListNamesByIDs(ctx context.Context, ids []string) (map[string]string, error) {
	result := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return result, nil
	}

	var providers []model.ModelProvider
	if err := s.db.WithContext(ctx).Select("id", "name").Where("id IN ?", ids).Find(&providers).Error; err != nil {
		return nil, err
	}
	for _, p := range providers {
		result[p.ID] = p.Name
	}
	return result, nil
}

// Create 插入一条新的供应商记录。
func (s *ModelProviderStore) Create(ctx context.Context, rec *model.ModelProvider) error {
	return s.db.WithContext(ctx).Create(rec).Error
}

// Save 保存已修改的供应商记录。
func (s *ModelProviderStore) Save(ctx context.Context, rec *model.ModelProvider) error {
	return s.db.WithContext(ctx).Save(rec).Error
}

// UpdateEnabled 更新供应商启停状态，返回受影响行数。
func (s *ModelProviderStore) UpdateEnabled(ctx context.Context, id string, enabled bool) (int64, error) {
	res := s.db.WithContext(ctx).Model(&model.ModelProvider{}).Where("id = ?", id).Update("enabled", enabled)
	return res.RowsAffected, res.Error
}

// Delete 按主键 ID 删除供应商，返回受影响行数。
func (s *ModelProviderStore) Delete(ctx context.Context, id string) (int64, error) {
	res := s.db.WithContext(ctx).Delete(&model.ModelProvider{}, "id = ?", id)
	return res.RowsAffected, res.Error
}
