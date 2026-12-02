package srv

import (
	"Buding-Harness/internal/store/model"
	"Buding-Harness/internal/web/model/request"
	"Buding-Harness/internal/web/model/response"
	pkgauth "Buding-Harness/pkg/auth"
	"context"
	"log/slog"
	"strings"

	"gorm.io/gorm"
)

// APIKeyService 封装外部访问 Key 的创建、删除、分页列表查询与密钥解析。
type APIKeyService struct {
	db    *gorm.DB
	codec *pkgauth.KeyCodec
}

// NewAPIKeyService 创建 APIKey 服务实例；若 secret 为空则跳过编解码器初始化，待创建/解析时提示配置。
func NewAPIKeyService(db *gorm.DB, secret string) *APIKeyService {
	var codec *pkgauth.KeyCodec
	if strings.TrimSpace(secret) != "" {
		c, err := pkgauth.NewKeyCodec(secret)
		if err != nil {
			slog.Warn("init api key codec failed", slog.String("error", err.Error()))
		} else {
			codec = c
		}
	}
	return &APIKeyService{
		db:    db,
		codec: codec,
	}
}

// List 支持分页与按名称模糊查询外部访问 Key 列表（按创建时间倒序）。
func (s *APIKeyService) List(ctx context.Context, req *request.APIKeyListRequest) (response.PageResponse[response.APIKeyResponse], error) {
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

	query := s.db.WithContext(ctx).Model(&model.APIKey{})
	if keyword != "" {
		query = query.Where("LOWER(name) LIKE ?", "%"+keyword+"%")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return response.PageResponse[response.APIKeyResponse]{}, response.Internal("count api keys failed", err)
	}

	var rows []model.APIKey
	if err := query.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return response.PageResponse[response.APIKeyResponse]{}, response.Internal("list api keys failed", err)
	}

	items := make([]response.APIKeyResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAPIKeyResponse(row))
	}

	totalPage := int((total + int64(pageSize) - 1) / int64(pageSize))
	return response.PageResponse[response.APIKeyResponse]{
		Items:     items,
		Total:     total,
		Page:      page,
		PageSize:  pageSize,
		TotalPage: totalPage,
	}, nil
}

// Create 生成加密后的外部访问 Key 并落库，完整 Key 仅在本次返回。
func (s *APIKeyService) Create(ctx context.Context, req *request.APIKeyCreateRequest) (*response.APIKeyCreateResponse, error) {
	if s.codec == nil {
		return nil, response.BadRequest("auth.secret 未配置，请在 configs/config.toml 中设置后再生成 Key")
	}

	rawKey, claims, err := s.codec.Generate(req.StartAt, req.EndAt)
	if err != nil {
		return nil, response.BadRequest(err.Error())
	}

	rec := model.APIKey{
		ID:        claims.ID,
		Name:      strings.TrimSpace(req.Name),
		KeyPrefix: pkgauth.MaskPrefix(rawKey),
		StartAt:   claims.StartAt,
		EndAt:     claims.EndAt,
		Enabled:   true,
	}
	if err := s.db.WithContext(ctx).Create(&rec).Error; err != nil {
		return nil, response.Internal("create api key failed", err)
	}

	return &response.APIKeyCreateResponse{
		APIKeyResponse: toAPIKeyResponse(rec),
		Key:            rawKey,
	}, nil
}

// Delete 按 ID 吊销并删除指定的外部访问 Key。
func (s *APIKeyService) Delete(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	res := s.db.WithContext(ctx).Delete(&model.APIKey{}, "id = ?", id)
	if res.Error != nil {
		return response.Internal("delete api key failed", res.Error)
	}
	if res.RowsAffected == 0 {
		return response.NotFound("api key not found: " + id)
	}
	return nil
}

// ParseKey 解密外部访问 Key 并还原其随机串 ID、开始时间与结束时间。
func (s *APIKeyService) ParseKey(rawKey string) (pkgauth.KeyClaims, error) {
	if s.codec == nil {
		return pkgauth.KeyClaims{}, response.BadRequest("auth.secret 未配置")
	}
	return s.codec.Parse(rawKey)
}

func toAPIKeyResponse(rec model.APIKey) response.APIKeyResponse {
	status := response.StatusDisabled
	if rec.Enabled {
		status = response.StatusEnabled
	}
	return response.APIKeyResponse{
		ID:         rec.ID,
		Name:       rec.Name,
		KeyPrefix:  rec.KeyPrefix,
		StartAt:    rec.StartAt,
		EndAt:      rec.EndAt,
		Status:     status,
		LastUsedAt: rec.LastUsedAt,
		LastUsedIP: rec.LastUsedIP,
		CreatedAt:  rec.CreatedAt,
		UpdatedAt:  rec.UpdatedAt,
	}
}
