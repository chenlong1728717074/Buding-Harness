package request

import (
	"errors"
	"strings"
	"time"
)

// APIKeyListRequest 用于分页及按名称模糊查询外部访问 Key 列表。
type APIKeyListRequest struct {
	PageQuery
	Name string `form:"name" binding:"omitempty,max=128"`
}

// APIKeyCreateRequest 用于创建新的外部访问 Key。
type APIKeyCreateRequest struct {
	Name    string `json:"name" binding:"required,max=128"`
	StartAt int64  `json:"start_at" binding:"omitempty,min=0"` // 生效时间（Unix 秒，0 表示立即生效）
	EndAt   int64  `json:"end_at" binding:"omitempty,min=0"`   // 失效时间（Unix 秒，0 表示永不过期）
}

// Validate 执行跨字段时间窗校验。
func (r *APIKeyCreateRequest) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return errors.New("name 不能为空")
	}
	if r.StartAt > 0 && r.EndAt > 0 && r.EndAt <= r.StartAt {
		return errors.New("end_at 必须大于 start_at")
	}
	if r.EndAt > 0 && r.EndAt <= time.Now().Unix() {
		return errors.New("end_at 不能早于当前时间")
	}
	return nil
}

// APIKeyIDRequest 用于按 ID 删除单个外部访问 Key。
type APIKeyIDRequest struct {
	ID string `uri:"id" form:"id" binding:"required,max=64"`
}
