package request

// SkillsListRequest 用于分页及按名称模糊查询 Skills 列表。
type SkillsListRequest struct {
	PageQuery
	Name string `form:"name" binding:"omitempty,max=64"`
}
