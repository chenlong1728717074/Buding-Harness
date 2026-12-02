package response

// SkillResponse 描述列表中的单个 Skill 信息（仅包含 name、description、compatibility）。
type SkillResponse struct {
	Name          string `json:"name"`
	Description   string `json:"description"`
	Compatibility string `json:"compatibility"`
}
