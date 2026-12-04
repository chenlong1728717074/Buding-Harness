package store

import (
	"Buding-Harness/internal/store/model"
	"context"
	"strings"

	"gorm.io/gorm"
)

// LLMModelStore 封装 models 表的全部数据库操作。
type LLMModelStore struct {
	db *gorm.DB
}

// NewLLMModelStore 创建 LLMModelStore 实例。
func NewLLMModelStore(db *gorm.DB) *LLMModelStore {
	return &LLMModelStore{db: db}
}

// List 支持按供应商与名称模糊过滤并分页查询模型列表（默认模型优先）。
func (s *LLMModelStore) List(ctx context.Context, providerID, keyword string, page, pageSize int) ([]model.LLMModel, int64, error) {
	query := s.db.WithContext(ctx).Model(&model.LLMModel{})
	if pid := strings.TrimSpace(providerID); pid != "" {
		query = query.Where("provider_id = ?", pid)
	}
	if kw := strings.ToLower(strings.TrimSpace(keyword)); kw != "" {
		like := "%" + kw + "%"
		query = query.Where("LOWER(model_name) LIKE ? OR LOWER(display_name) LIKE ?", like, like)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []model.LLMModel
	if err := query.Order("is_default DESC, created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// GetByID 按主键 ID 查询单个模型。
func (s *LLMModelStore) GetByID(ctx context.Context, id string) (*model.LLMModel, error) {
	var rec model.LLMModel
	if err := s.db.WithContext(ctx).First(&rec, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

// Exists 判断指定模型是否存在。
func (s *LLMModelStore) Exists(ctx context.Context, id string) (bool, error) {
	var cnt int64
	if err := s.db.WithContext(ctx).Model(&model.LLMModel{}).Where("id = ?", id).Count(&cnt).Error; err != nil {
		return false, err
	}
	return cnt > 0, nil
}

// CountByProvider 统计指定供应商下的模型数量。
func (s *LLMModelStore) CountByProvider(ctx context.Context, providerID string) (int64, error) {
	var cnt int64
	if err := s.db.WithContext(ctx).Model(&model.LLMModel{}).Where("provider_id = ?", providerID).Count(&cnt).Error; err != nil {
		return 0, err
	}
	return cnt, nil
}

// CountByProviderIDs 批量统计多个供应商各自的模型数量。
func (s *LLMModelStore) CountByProviderIDs(ctx context.Context, providerIDs []string) (map[string]int64, error) {
	result := make(map[string]int64, len(providerIDs))
	if len(providerIDs) == 0 {
		return result, nil
	}

	type countRow struct {
		ProviderID string
		Cnt        int64
	}
	var rows []countRow
	err := s.db.WithContext(ctx).
		Model(&model.LLMModel{}).
		Select("provider_id, COUNT(*) AS cnt").
		Where("provider_id IN ?", providerIDs).
		Group("provider_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		result[r.ProviderID] = r.Cnt
	}
	return result, nil
}

// ListByIDs 批量按 ID 查询模型基础信息。
func (s *LLMModelStore) ListByIDs(ctx context.Context, ids []string) ([]model.LLMModel, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var models []model.LLMModel
	if err := s.db.WithContext(ctx).Select("id", "display_name", "model_name").Where("id IN ?", ids).Find(&models).Error; err != nil {
		return nil, err
	}
	return models, nil
}

// Create 新增模型；若设为默认模型则在事务内先清除其他默认标记。
func (s *LLMModelStore) Create(ctx context.Context, rec *model.LLMModel) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if rec.IsDefault {
			if err := tx.Model(&model.LLMModel{}).Where("is_default = ?", true).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Create(rec).Error
	})
}

// Save 保存已修改的模型；若设为默认模型则在事务内清除其他默认标记。
func (s *LLMModelStore) Save(ctx context.Context, rec *model.LLMModel) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if rec.IsDefault {
			if err := tx.Model(&model.LLMModel{}).Where("id <> ? AND is_default = ?", rec.ID, true).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Save(rec).Error
	})
}

// UpdateEnabled 更新模型启停状态，返回受影响行数。
func (s *LLMModelStore) UpdateEnabled(ctx context.Context, id string, enabled bool) (int64, error) {
	res := s.db.WithContext(ctx).Model(&model.LLMModel{}).Where("id = ?", id).Update("enabled", enabled)
	return res.RowsAffected, res.Error
}

// SetDefault 事务内将指定模型设为全局唯一默认并置为启用。
func (s *LLMModelStore) SetDefault(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.LLMModel{}).Where("id <> ? AND is_default = ?", id, true).Update("is_default", false).Error; err != nil {
			return err
		}
		return tx.Model(&model.LLMModel{}).Where("id = ?", id).Updates(map[string]any{
			"is_default": true,
			"enabled":    true,
		}).Error
	})
}

// DeleteAndUnbindAgents 事务内解绑引用该模型的智能体并删除模型，返回被删除的模型行数。
func (s *LLMModelStore) DeleteAndUnbindAgents(ctx context.Context, id string) (int64, error) {
	var rowsAffected int64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Agent{}).Where("model_id = ?", id).Update("model_id", "").Error; err != nil {
			return err
		}
		res := tx.Delete(&model.LLMModel{}, "id = ?", id)
		rowsAffected = res.RowsAffected
		return res.Error
	})
	return rowsAffected, err
}
