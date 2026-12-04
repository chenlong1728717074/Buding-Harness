package store

import (
	"Buding-Harness/internal/store/model"
	"context"
	"strings"

	"gorm.io/gorm"
)

// AgentStore 封装 agents 表的全部数据库操作。
type AgentStore struct {
	db *gorm.DB
}

// NewAgentStore 创建 AgentStore 实例。
func NewAgentStore(db *gorm.DB) *AgentStore {
	return &AgentStore{db: db}
}

// List 按名称或 ID 模糊过滤并分页查询智能体列表（内置 main 置顶）。
func (s *AgentStore) List(ctx context.Context, keyword string, page, pageSize int) ([]model.Agent, int64, error) {
	query := s.db.WithContext(ctx).Model(&model.Agent{})
	if kw := strings.ToLower(strings.TrimSpace(keyword)); kw != "" {
		like := "%" + kw + "%"
		query = query.Where("LOWER(name) LIKE ? OR LOWER(id) LIKE ?", like, like)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []model.Agent
	err := query.Order("CASE WHEN id = 'main' THEN 0 ELSE 1 END, created_at ASC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// GetByID 按主键 ID 查询单个智能体。
func (s *AgentStore) GetByID(ctx context.Context, id string) (*model.Agent, error) {
	var rec model.Agent
	if err := s.db.WithContext(ctx).First(&rec, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

// Create 插入一条新的智能体记录。
func (s *AgentStore) Create(ctx context.Context, rec *model.Agent) error {
	return s.db.WithContext(ctx).Create(rec).Error
}

// Save 保存已修改的智能体记录。
func (s *AgentStore) Save(ctx context.Context, rec *model.Agent) error {
	return s.db.WithContext(ctx).Save(rec).Error
}

// UpdateEnabled 更新智能体启停状态，返回受影响行数。
func (s *AgentStore) UpdateEnabled(ctx context.Context, id string, enabled bool) (int64, error) {
	res := s.db.WithContext(ctx).Model(&model.Agent{}).Where("id = ?", id).Update("enabled", enabled)
	return res.RowsAffected, res.Error
}

// Delete 按主键 ID 删除智能体，返回受影响行数。
func (s *AgentStore) Delete(ctx context.Context, id string) (int64, error) {
	res := s.db.WithContext(ctx).Delete(&model.Agent{}, "id = ?", id)
	return res.RowsAffected, res.Error
}
