package srv

import (
	"Buding-Harness/internal/store/model"
	"Buding-Harness/internal/web/model/request"
	"Buding-Harness/internal/web/model/response"
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"
)

const (
	defaultContextWindow   = 128000
	defaultMaxOutputTokens = 4096
)

// LLMModelService 封装模型表的增删改查、启停状态与全局默认模型切换。
type LLMModelService struct {
	db *gorm.DB
}

// NewLLMModelService 创建模型服务实例。
func NewLLMModelService(db *gorm.DB) *LLMModelService {
	return &LLMModelService{db: db}
}

// List 支持分页、按供应商筛选及按名称模糊查询模型列表。
func (s *LLMModelService) List(ctx context.Context, req *request.LLMModelListRequest) (response.PageResponse[response.LLMModelResponse], error) {
	page, pageSize := 1, 10
	var providerID, keyword string
	if req != nil {
		if req.Page > 0 {
			page = req.Page
		}
		if req.PageSize > 0 {
			pageSize = req.PageSize
		}
		providerID = strings.TrimSpace(req.ProviderID)
		keyword = strings.ToLower(strings.TrimSpace(req.Name))
	}

	query := s.db.WithContext(ctx).Model(&model.LLMModel{})
	if providerID != "" {
		query = query.Where("provider_id = ?", providerID)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("LOWER(model_name) LIKE ? OR LOWER(display_name) LIKE ?", like, like)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return response.PageResponse[response.LLMModelResponse]{}, response.Internal("count models failed", err)
	}

	var rows []model.LLMModel
	if err := query.Order("is_default DESC, created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return response.PageResponse[response.LLMModelResponse]{}, response.Internal("list models failed", err)
	}

	providerNames, err := s.loadProviderNames(ctx, rows)
	if err != nil {
		return response.PageResponse[response.LLMModelResponse]{}, response.Internal("load provider names failed", err)
	}

	items := make([]response.LLMModelResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toLLMModelResponse(row, providerNames[row.ProviderID]))
	}

	totalPage := int((total + int64(pageSize) - 1) / int64(pageSize))
	return response.PageResponse[response.LLMModelResponse]{
		Items:     items,
		Total:     total,
		Page:      page,
		PageSize:  pageSize,
		TotalPage: totalPage,
	}, nil
}

// Get 查询单个模型详情。
func (s *LLMModelService) Get(ctx context.Context, id string) (*response.LLMModelResponse, error) {
	id = strings.TrimSpace(id)
	var rec model.LLMModel
	if err := s.db.WithContext(ctx).First(&rec, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("model not found: " + id)
		}
		return nil, response.Internal("get model failed", err)
	}

	var provider model.ModelProvider
	_ = s.db.WithContext(ctx).Select("id", "name").First(&provider, "id = ?", rec.ProviderID).Error

	resp := toLLMModelResponse(rec, provider.Name)
	return &resp, nil
}

// Create 新增模型配置，校验所属供应商存在，并在设为默认时事务清除其他默认标记。
func (s *LLMModelService) Create(ctx context.Context, req *request.LLMModelRequest) (*response.LLMModelResponse, error) {
	providerID := strings.TrimSpace(req.ProviderID)
	if err := s.ensureProviderExists(ctx, providerID); err != nil {
		return nil, err
	}

	id := strings.TrimSpace(req.ID)
	if id == "" {
		var err error
		id, err = newShortID("mdl")
		if err != nil {
			return nil, response.Internal("generate model id failed", err)
		}
	}

	modelName := strings.TrimSpace(req.ModelName)
	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		displayName = modelName
	}
	contextWindow := req.ContextWindow
	if contextWindow <= 0 {
		contextWindow = defaultContextWindow
	}
	maxOutput := req.MaxOutputTokens
	if maxOutput <= 0 {
		maxOutput = defaultMaxOutputTokens
	}
	supportsTools := true
	if req.SupportsTools != nil {
		supportsTools = *req.SupportsTools
	}
	supportsVision := false
	if req.SupportsVision != nil {
		supportsVision = *req.SupportsVision
	}
	isDefault := false
	if req.IsDefault != nil {
		isDefault = *req.IsDefault
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	rec := model.LLMModel{
		ID:              id,
		ProviderID:      providerID,
		ModelName:       modelName,
		DisplayName:     displayName,
		ContextWindow:   contextWindow,
		MaxOutputTokens: maxOutput,
		SupportsTools:   supportsTools,
		SupportsVision:  supportsVision,
		IsDefault:       isDefault,
		Enabled:         enabled,
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if rec.IsDefault {
			if err := tx.Model(&model.LLMModel{}).Where("is_default = ?", true).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Create(&rec).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, response.BadRequest("model already exists: " + id)
		}
		return nil, response.Internal("create model failed", err)
	}
	return s.Get(ctx, rec.ID)
}

// Update 修改已有模型配置。
func (s *LLMModelService) Update(ctx context.Context, req *request.LLMModelRequest) (*response.LLMModelResponse, error) {
	id := strings.TrimSpace(req.ID)
	var rec model.LLMModel
	if err := s.db.WithContext(ctx).First(&rec, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("model not found: " + id)
		}
		return nil, response.Internal("get model failed", err)
	}

	providerID := strings.TrimSpace(req.ProviderID)
	if err := s.ensureProviderExists(ctx, providerID); err != nil {
		return nil, err
	}

	rec.ProviderID = providerID
	rec.ModelName = strings.TrimSpace(req.ModelName)
	if displayName := strings.TrimSpace(req.DisplayName); displayName != "" {
		rec.DisplayName = displayName
	} else {
		rec.DisplayName = rec.ModelName
	}
	if req.ContextWindow > 0 {
		rec.ContextWindow = req.ContextWindow
	}
	if req.MaxOutputTokens > 0 {
		rec.MaxOutputTokens = req.MaxOutputTokens
	}
	if req.SupportsTools != nil {
		rec.SupportsTools = *req.SupportsTools
	}
	if req.SupportsVision != nil {
		rec.SupportsVision = *req.SupportsVision
	}
	if req.IsDefault != nil {
		rec.IsDefault = *req.IsDefault
	}
	if req.Enabled != nil {
		rec.Enabled = *req.Enabled
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if rec.IsDefault {
			if err := tx.Model(&model.LLMModel{}).Where("id <> ? AND is_default = ?", rec.ID, true).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Save(&rec).Error
	})
	if err != nil {
		return nil, response.Internal("update model failed", err)
	}
	return s.Get(ctx, rec.ID)
}

// UpdateStatus 切换模型启停状态。
func (s *LLMModelService) UpdateStatus(ctx context.Context, req *response.StatusRequest) (*response.LLMModelResponse, error) {
	id := strings.TrimSpace(req.Key)
	res := s.db.WithContext(ctx).Model(&model.LLMModel{}).Where("id = ?", id).Update("enabled", req.Status == response.StatusEnabled)
	if res.Error != nil {
		return nil, response.Internal("update model status failed", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, response.NotFound("model not found: " + id)
	}
	return s.Get(ctx, id)
}

// SetDefault 将指定模型设为全局默认模型（同时自动启用该模型并清除其他默认标记）。
func (s *LLMModelService) SetDefault(ctx context.Context, id string) (*response.LLMModelResponse, error) {
	id = strings.TrimSpace(id)
	var rec model.LLMModel
	if err := s.db.WithContext(ctx).First(&rec, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("model not found: " + id)
		}
		return nil, response.Internal("get model failed", err)
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.LLMModel{}).Where("id <> ? AND is_default = ?", id, true).Update("is_default", false).Error; err != nil {
			return err
		}
		return tx.Model(&model.LLMModel{}).Where("id = ?", id).Updates(map[string]any{
			"is_default": true,
			"enabled":    true,
		}).Error
	})
	if err != nil {
		return nil, response.Internal("set default model failed", err)
	}
	return s.Get(ctx, id)
}

// Delete 删除模型，并将绑定该模型的智能体 model_id 置空（自动回退到全局默认模型）。
func (s *LLMModelService) Delete(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	var rowsAffected int64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Agent{}).Where("model_id = ?", id).Update("model_id", "").Error; err != nil {
			return err
		}
		res := tx.Delete(&model.LLMModel{}, "id = ?", id)
		rowsAffected = res.RowsAffected
		return res.Error
	})
	if err != nil {
		return response.Internal("delete model failed", err)
	}
	if rowsAffected == 0 {
		return response.NotFound("model not found: " + id)
	}
	return nil
}

func (s *LLMModelService) ensureProviderExists(ctx context.Context, providerID string) error {
	var cnt int64
	if err := s.db.WithContext(ctx).Model(&model.ModelProvider{}).Where("id = ?", providerID).Count(&cnt).Error; err != nil {
		return response.Internal("check model provider failed", err)
	}
	if cnt == 0 {
		return response.BadRequest("model provider not found: " + providerID)
	}
	return nil
}

func (s *LLMModelService) loadProviderNames(ctx context.Context, models []model.LLMModel) (map[string]string, error) {
	result := make(map[string]string, len(models))
	if len(models) == 0 {
		return result, nil
	}

	seen := make(map[string]struct{}, len(models))
	ids := make([]string, 0, len(models))
	for _, m := range models {
		if _, ok := seen[m.ProviderID]; !ok {
			seen[m.ProviderID] = struct{}{}
			ids = append(ids, m.ProviderID)
		}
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

func toLLMModelResponse(rec model.LLMModel, providerName string) response.LLMModelResponse {
	status := response.StatusDisabled
	if rec.Enabled {
		status = response.StatusEnabled
	}
	return response.LLMModelResponse{
		ID:              rec.ID,
		ProviderID:      rec.ProviderID,
		ProviderName:    providerName,
		ModelName:       rec.ModelName,
		DisplayName:     rec.DisplayName,
		ContextWindow:   rec.ContextWindow,
		MaxOutputTokens: rec.MaxOutputTokens,
		SupportsTools:   rec.SupportsTools,
		SupportsVision:  rec.SupportsVision,
		IsDefault:       rec.IsDefault,
		Status:          status,
		CreatedAt:       rec.CreatedAt,
		UpdatedAt:       rec.UpdatedAt,
	}
}
