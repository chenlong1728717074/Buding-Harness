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
)

const (
	defaultAgentMaxSteps = 20
	defaultAgentMaxDepth = 1
)

// AgentService 封装智能体岗位的增删改查与启停状态管理。
type AgentService struct {
	agents *store.AgentStore
	models *store.LLMModelStore
}

// NewAgentService 创建智能体服务实例。
func NewAgentService(agents *store.AgentStore, models *store.LLMModelStore) *AgentService {
	return &AgentService{
		agents: agents,
		models: models,
	}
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
		keyword = req.Name
	}

	rows, total, err := s.agents.List(ctx, keyword, page, pageSize)
	if err != nil {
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
	rec, err := s.agents.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, response.NotFound("agent not found: " + id)
		}
		return nil, response.Internal("get agent failed", err)
	}

	var modelName string
	if rec.ModelID != "" {
		if m, err := s.models.GetByID(ctx, rec.ModelID); err == nil {
			modelName = pickModelDisplayName(*m)
		}
	}

	resp := toAgentResponse(*rec, modelName)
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
		ID:           id,
		Name:         strings.TrimSpace(req.Name),
		Description:  strings.TrimSpace(req.Description),
		SystemPrompt: req.SystemPrompt,
		ModelID:      modelID,
		SkillsJSON:   encodeStringSlice(req.Skills),
		McpsJSON:     encodeStringSlice(req.Mcps),
		ToolsJSON:    encodeStringSlice(req.Tools),
		MaxSteps:     maxSteps,
		MaxDepth:     maxDepth,
		Enabled:      enabled,
	}
	if err := s.agents.Create(ctx, &rec); err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return nil, response.BadRequest("agent already exists: " + id)
		}
		return nil, response.Internal("create agent failed", err)
	}
	return s.Get(ctx, rec.ID)
}

// Update 修改已有智能体配置。
func (s *AgentService) Update(ctx context.Context, req *request.AgentRequest) (*response.AgentResponse, error) {
	id := strings.TrimSpace(req.ID)
	rec, err := s.agents.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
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
	if req.MaxSteps > 0 {
		rec.MaxSteps = req.MaxSteps
	}
	if req.MaxDepth != nil {
		rec.MaxDepth = *req.MaxDepth
	}
	if req.Enabled != nil {
		rec.Enabled = *req.Enabled
	}

	if err := s.agents.Save(ctx, rec); err != nil {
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

	rows, err := s.agents.UpdateEnabled(ctx, id, req.Status == response.StatusEnabled)
	if err != nil {
		return nil, response.Internal("update agent status failed", err)
	}
	if rows == 0 {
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

	rows, err := s.agents.Delete(ctx, id)
	if err != nil {
		return response.Internal("delete agent failed", err)
	}
	if rows == 0 {
		return response.NotFound("agent not found: " + id)
	}
	return nil
}

func (s *AgentService) ensureModelExists(ctx context.Context, modelID string) error {
	exists, err := s.models.Exists(ctx, modelID)
	if err != nil {
		return response.Internal("check model failed", err)
	}
	if !exists {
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

	models, err := s.models.ListByIDs(ctx, ids)
	if err != nil {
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
