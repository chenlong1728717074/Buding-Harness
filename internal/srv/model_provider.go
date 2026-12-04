package srv

import (
	"Buding-Harness/internal/store"
	"Buding-Harness/internal/store/model"
	"Buding-Harness/internal/web/model/request"
	"Buding-Harness/internal/web/model/response"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

// ModelProviderService 封装大模型供应商的增删改查与启停状态管理。
type ModelProviderService struct {
	providers *store.ModelProviderStore
	models    *store.LLMModelStore
}

// NewModelProviderService 创建供应商服务实例。
func NewModelProviderService(providers *store.ModelProviderStore, models *store.LLMModelStore) *ModelProviderService {
	return &ModelProviderService{
		providers: providers,
		models:    models,
	}
}

// List 支持分页与按名称模糊查询供应商列表，并附带旗下模型数量。
func (s *ModelProviderService) List(ctx context.Context, req *request.ModelProviderListRequest) (response.PageResponse[response.ModelProviderResponse], error) {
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

	rows, total, err := s.providers.List(ctx, keyword, page, pageSize)
	if err != nil {
		return response.PageResponse[response.ModelProviderResponse]{}, response.Internal("list model providers failed", err)
	}

	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	counts, err := s.models.CountByProviderIDs(ctx, ids)
	if err != nil {
		return response.PageResponse[response.ModelProviderResponse]{}, response.Internal("count provider models failed", err)
	}

	items := make([]response.ModelProviderResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toModelProviderResponse(row, counts[row.ID]))
	}

	totalPage := int((total + int64(pageSize) - 1) / int64(pageSize))
	return response.PageResponse[response.ModelProviderResponse]{
		Items:     items,
		Total:     total,
		Page:      page,
		PageSize:  pageSize,
		TotalPage: totalPage,
	}, nil
}

// Get 查询单个供应商详情。
func (s *ModelProviderService) Get(ctx context.Context, id string) (*response.ModelProviderResponse, error) {
	id = strings.TrimSpace(id)
	rec, err := s.providers.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, response.NotFound("model provider not found: " + id)
		}
		return nil, response.Internal("get model provider failed", err)
	}

	modelCount, err := s.models.CountByProvider(ctx, rec.ID)
	if err != nil {
		return nil, response.Internal("count provider models failed", err)
	}

	resp := toModelProviderResponse(*rec, modelCount)
	return &resp, nil
}

// Create 新增模型供应商。
func (s *ModelProviderService) Create(ctx context.Context, req *request.ModelProviderRequest) (*response.ModelProviderResponse, error) {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		var err error
		id, err = newShortID("prv")
		if err != nil {
			return nil, response.Internal("generate provider id failed", err)
		}
	}

	protocol := strings.ToLower(strings.TrimSpace(req.Protocol))
	if protocol == "" {
		protocol = "openai"
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	rec := model.ModelProvider{
		ID:       id,
		Name:     strings.TrimSpace(req.Name),
		Protocol: protocol,
		BaseURL:  strings.TrimRight(strings.TrimSpace(req.BaseURL), "/"),
		APIKey:   strings.TrimSpace(req.APIKey),
		Enabled:  enabled,
	}
	if err := s.providers.Create(ctx, &rec); err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return nil, response.BadRequest("model provider already exists: " + id)
		}
		return nil, response.Internal("create model provider failed", err)
	}

	resp := toModelProviderResponse(rec, 0)
	return &resp, nil
}

// Update 修改已有模型供应商（api_key 留空时保留原密钥，避免误清空）。
func (s *ModelProviderService) Update(ctx context.Context, req *request.ModelProviderRequest) (*response.ModelProviderResponse, error) {
	id := strings.TrimSpace(req.ID)
	rec, err := s.providers.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, response.NotFound("model provider not found: " + id)
		}
		return nil, response.Internal("get model provider failed", err)
	}

	rec.Name = strings.TrimSpace(req.Name)
	if protocol := strings.ToLower(strings.TrimSpace(req.Protocol)); protocol != "" {
		rec.Protocol = protocol
	}
	rec.BaseURL = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if apiKey := strings.TrimSpace(req.APIKey); apiKey != "" {
		rec.APIKey = apiKey
	}
	if req.Enabled != nil {
		rec.Enabled = *req.Enabled
	}

	if err := s.providers.Save(ctx, rec); err != nil {
		return nil, response.Internal("update model provider failed", err)
	}
	return s.Get(ctx, rec.ID)
}

// UpdateStatus 切换供应商启停状态。
func (s *ModelProviderService) UpdateStatus(ctx context.Context, req *response.StatusRequest) (*response.ModelProviderResponse, error) {
	id := strings.TrimSpace(req.Key)
	rows, err := s.providers.UpdateEnabled(ctx, id, req.Status == response.StatusEnabled)
	if err != nil {
		return nil, response.Internal("update model provider status failed", err)
	}
	if rows == 0 {
		return nil, response.NotFound("model provider not found: " + id)
	}
	return s.Get(ctx, id)
}

// Delete 删除供应商（若旗下仍有关联模型则拒绝删除，防止孤儿模型）。
func (s *ModelProviderService) Delete(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)

	modelCount, err := s.models.CountByProvider(ctx, id)
	if err != nil {
		return response.Internal("check provider models failed", err)
	}
	if modelCount > 0 {
		return response.BadRequest(fmt.Sprintf("该供应商下仍有 %d 个关联模型，请先删除对应模型", modelCount))
	}

	rows, err := s.providers.Delete(ctx, id)
	if err != nil {
		return response.Internal("delete model provider failed", err)
	}
	if rows == 0 {
		return response.NotFound("model provider not found: " + id)
	}
	return nil
}

func toModelProviderResponse(rec model.ModelProvider, modelCount int64) response.ModelProviderResponse {
	status := response.StatusDisabled
	if rec.Enabled {
		status = response.StatusEnabled
	}
	return response.ModelProviderResponse{
		ID:           rec.ID,
		Name:         rec.Name,
		Protocol:     rec.Protocol,
		BaseURL:      rec.BaseURL,
		APIKeyMasked: maskSecret(rec.APIKey),
		HasAPIKey:    rec.APIKey != "",
		ModelCount:   modelCount,
		Status:       status,
		CreatedAt:    rec.CreatedAt,
		UpdatedAt:    rec.UpdatedAt,
	}
}

func maskSecret(secret string) string {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return ""
	}
	if len(secret) <= 8 {
		return "****"
	}
	return secret[:4] + "****" + secret[len(secret)-4:]
}

func newShortID(prefix string) (string, error) {
	var b [8]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return "", err
	}
	return prefix + "_" + hex.EncodeToString(b[:]), nil
}
