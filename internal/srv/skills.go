package srv

import (
	"Buding-Harness/internal/web/model/request"
	"Buding-Harness/internal/web/model/response"
	pkgskills "Buding-Harness/pkg/skills"
	"slices"
	"strings"
)

// SkillsService 封装本地 Skills 列表查询逻辑。
type SkillsService struct {
	loader *pkgskills.SkillLoader
}

// NewSkillsService 创建 Skills 服务实例；loader 为 nil 时使用默认加载器。
func NewSkillsService(loader *pkgskills.SkillLoader) *SkillsService {
	if loader == nil {
		loader = pkgskills.NewSkillLoader()
	}
	return &SkillsService{loader: loader}
}

// List 支持按名称模糊过滤与分页查询本地可用 Skills（仅返回 name、description、compatibility）。
func (s *SkillsService) List(req *request.SkillsListRequest) response.PageResponse[response.SkillResponse] {
	var (
		keyword  string
		page     int
		pageSize int
	)
	if req != nil {
		keyword = strings.ToLower(strings.TrimSpace(req.Name))
		page = req.Page
		pageSize = req.PageSize
	}

	infos := s.loader.ListSkills()
	items := make([]response.SkillResponse, 0, len(infos))
	for _, info := range infos {
		if keyword != "" && !strings.Contains(strings.ToLower(info.Name), keyword) {
			continue
		}
		items = append(items, response.SkillResponse{
			Name:          info.Name,
			Description:   info.Description,
			Compatibility: info.Compatibility,
		})
	}
	slices.SortFunc(items, func(a, b response.SkillResponse) int {
		return strings.Compare(a.Name, b.Name)
	})

	return response.BuildPageResponse(items, page, pageSize)
}
