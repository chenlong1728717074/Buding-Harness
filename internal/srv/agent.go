package srv

import (
	"Buding-Harness/internal/store"
	"Buding-Harness/internal/store/model"
	"Buding-Harness/internal/web/model/request"
	"Buding-Harness/internal/web/model/response"
	"context"
	"encoding/json"
	"errors"
	"strings"

	"gorm.io/gorm"
)

const (
	defaultAgentMaxSteps = 20
	defaultAgentMaxDepth = 1
)

// AgentService 封装智能体岗位的增删改查与启停状态管理。
type AgentService struct {
	db *gorm.DB
}

// NewAgentService 创建智能体服务实例。
func NewAgentService(db *gorm.DB) *AgentService {
	return &AgentService{db: db}
}

// List 支持分页与按名称/ID 模糊查询智能体列表。
func (s *AgentService) List(ctx context.Context, req *request.AgentListRequest) (response.PageResponse[response.AgentResponse], error) {
	page, pageSize := 1, 10
	var keyword string
	if req != nil {
		if req.Page > 0 {
			page = req.Page
		}
		if req.PageSize > 0 {
			pageSize = req.PageSize
		}
		keyword = strings.ToLower(strings.TrimSpace(req.Name))
	}

	query := s.db.WithContext(ctx).Model(&model.Agent{})
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("LOWER(name) LIKE ? OR LOWER(id) LIKE ?", like, like)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return response.PageResponse[response.AgentResponse]{}, response.Internal("count agents failed", err)
	}

	var rows []model.Agent
	if err := query.Order("CASE WHEN id = 'main' THEN 0 ELSE 1 END, created_at ASC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&rows).Error; err != nil {
		return response.PageResponse[response.AgentResponse]{}, response.Internal("list agents failed", err)
	}

	modelNames, err := s.loadModelNames(ctx, rows)
	if err != nil {
		return response.PageResponse[response.AgentResponse]{}, response.Internal("load agent model names failed", err)
	}

	items := make([]response.AgentResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAgentResponse(row, modelNames[row.ModelID]))
	}

	totalPage := int((total + int64(pageSize) - 1) / int64(pageSize))
	return response.PageResponse[response.AgentResponse]{
		Items:     items,
		Total:     total,
		Page:      page,
		PageSize:  pageSize,
		TotalPage: totalPage,
	}, nil
}

// Get 查询单个智能体详情。
func (s *AgentService) Get(ctx context.Context, id string) (*response.AgentResponse, error) {
	id = strings.TrimSpace(id)
	var rec model.Agent
	if err := s.db.WithContext(ctx).First(&rec, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("agent not found: " + id)
		}
		return nil, response.Internal("get agent failed", err)
	}

	var modelName string
	if rec.ModelID != "" {
		var m model.LLMModel
		if err := s.db.WithContext(ctx).Select("id", "display_name", "model_name").First(&m, "id = ?", rec.ModelID).Error; err == nil {
			modelName = pickModelDisplayName(m)
		}
	}

	resp := toAgentResponse(rec, modelName)
	return &resp, nil
}

// Create 新增智能体配置。
func (s *AgentService) Create(ctx context.Context, req *request.AgentRequest) (*response.AgentResponse, error) {
	id := strings.TrimSpace(req.ID)
	modelID := strings.TrimSpace(req.ModelID)
	if modelID != "" {
		if err := s.ensureModelExists(ctx, modelID); err != nil {
			return nil, err
		}
	}

	maxSteps := req.MaxSteps
	if maxSteps <= 0 {
		maxSteps = defaultAgentMaxSteps
	}
	maxDepth := defaultAgentMaxDepth
	if req.MaxDepth != nil {
		maxDepth = *req.MaxDepth
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	rec := model.Agent{
		ID:            id,
		Name:          strings.TrimSpace(req.Name),
		Description:   strings.TrimSpace(req.Description),
		SystemPrompt:  req.SystemPrompt,
		ModelID:       modelID,
		SkillsJSON:    encodeStringSlice(req.Skills),
		McpsJSON:      encodeStringSlice(req.Mcps),
		ToolsJSON:     encodeStringSlice(req.Tools),
		SubAgentsJSON: encodeStringSlice(req.SubAgents),
		MaxSteps:      maxSteps,
		MaxDepth:      maxDepth,
		Enabled:       enabled,
	}
	if err := s.db.WithContext(ctx).Create(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, response.BadRequest("agent already exists: " + id)
		}
		return nil, response.Internal("create agent failed", err)
	}
	return s.Get(ctx, rec.ID)
}

// Update 修改已有智能体配置。
func (s *AgentService) Update(ctx context.Context, req *request.AgentRequest) (*response.AgentResponse, error) {
	id := strings.TrimSpace(req.ID)
	var rec model.Agent
	if err := s.db.WithContext(ctx).First(&rec, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("agent not found: " + id)
		}
		return nil, response.Internal("get agent failed", err)
	}

	modelID := strings.TrimSpace(req.ModelID)
	if modelID != "" {
		if err := s.ensureModelExists(ctx, modelID); err != nil {
			return nil, err
		}
	}

	rec.Name = strings.TrimSpace(req.Name)
	rec.Description = strings.TrimSpace(req.Description)
	rec.SystemPrompt = req.SystemPrompt
	rec.ModelID = modelID
	if req.Skills != nil {
		rec.SkillsJSON = encodeStringSlice(req.Skills)
	}
	if req.Mcps != nil {
		rec.McpsJSON = encodeStringSlice(req.Mcps)
	}
	if req.Tools != nil {
		rec.ToolsJSON = encodeStringSlice(req.Tools)
	}
	if req.SubAgents != nil {
		rec.SubAgentsJSON = encodeStringSlice(req.SubAgents)
	}
	if req.MaxSteps > 0 {
		rec.MaxSteps = req.MaxSteps
	}
	if req.MaxDepth != nil {
		rec.MaxDepth = *req.MaxDepth
	}
	if req.Enabled != nil {
		rec.Enabled = *req.Enabled
	}

	if err := s.db.WithContext(ctx).Save(&rec).Error; err != nil {
		return nil, response.Internal("update agent failed", err)
	}
	return s.Get(ctx, rec.ID)
}

// UpdateStatus 切换智能体启停状态（默认 main 主智能体不可禁用）。
func (s *AgentService) UpdateStatus(ctx context.Context, req *response.StatusRequest) (*response.AgentResponse, error) {
	id := strings.TrimSpace(req.Key)
	if id == store.DefaultMainAgentID && req.Status == response.StatusDisabled {
		return nil, response.BadRequest("默认主智能体 main 不允许禁用")
	}

	res := s.db.WithContext(ctx).Model(&model.Agent{}).Where("id = ?", id).Update("enabled", req.Status == response.StatusEnabled)
	if res.Error != nil {
		return nil, response.Internal("update agent status failed", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, response.NotFound("agent not found: " + id)
	}
	return s.Get(ctx, id)
}

// Delete 删除智能体（内置 main 主智能体受保护不可删除）。
func (s *AgentService) Delete(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == store.DefaultMainAgentID {
		return response.BadRequest("默认主智能体 main 不允许删除")
	}

	res := s.db.WithContext(ctx).Delete(&model.Agent{}, "id = ?", id)
	if res.Error != nil {
		return response.Internal("delete agent failed", res.Error)
	}
	if res.RowsAffected == 0 {
		return response.NotFound("agent not found: " + id)
	}
	return nil
}

func (s *AgentService) ensureModelExists(ctx context.Context, modelID string) error {
	var cnt int64
	if err := s.db.WithContext(ctx).Model(&model.LLMModel{}).Where("id = ?", modelID).Count(&cnt).Error; err != nil {
		return response.Internal("check model failed", err)
	}
	if cnt == 0 {
		return response.BadRequest("model not found: " + modelID)
	}
	return nil
}

func (s *AgentService) loadModelNames(ctx context.Context, agents []model.Agent) (map[string]string, error) {
	result := make(map[string]string, len(agents))
	seen := make(map[string]struct{}, len(agents))
	ids := make([]string, 0, len(agents))
	for _, a := range agents {
		if a.ModelID == "" {
			continue
		}
		if _, ok := seen[a.ModelID]; !ok {
			seen[a.ModelID] = struct{}{}
			ids = append(ids, a.ModelID)
		}
	}
	if len(ids) == 0 {
		return result, nil
	}

	var models []model.LLMModel
	if err := s.db.WithContext(ctx).Select("id", "display_name", "model_name").Where("id IN ?", ids).Find(&models).Error; err != nil {
		return nil, err
	}
	for _, m := range models {
		result[m.ID] = pickModelDisplayName(m)
	}
	return result, nil
}

func pickModelDisplayName(m model.LLMModel) string {
	if m.DisplayName != "" {
		return m.DisplayName
	}
	return m.ModelName
}

func toAgentResponse(rec model.Agent, modelName string) response.AgentResponse {
	status := response.StatusDisabled
	if rec.Enabled {
		status = response.StatusEnabled
	}
	return response.AgentResponse{
		ID:           rec.ID,
		Name:         rec.Name,
		Description:  rec.Description,
		SystemPrompt: rec.SystemPrompt,
		ModelID:      rec.ModelID,
		ModelName:    modelName,
		Skills:       decodeStringSlice(rec.SkillsJSON),
		Mcps:         decodeStringSlice(rec.McpsJSON),
		Tools:        decodeStringSlice(rec.ToolsJSON),
		SubAgents:    decodeStringSlice(rec.SubAgentsJSON),
		MaxSteps:     rec.MaxSteps,
		MaxDepth:     rec.MaxDepth,
		Status:       status,
		CreatedAt:    rec.CreatedAt,
		UpdatedAt:    rec.UpdatedAt,
	}
}

func encodeStringSlice(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	cleaned := make([]string, 0, len(items))
	for _, item := range items {
		if v := strings.TrimSpace(item); v != "" {
			cleaned = append(cleaned, v)
		}
	}
	data, err := json.Marshal(cleaned)
	if err != nil {
		return "[]"
	}
	return string(data)
}

func decodeStringSlice(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}
