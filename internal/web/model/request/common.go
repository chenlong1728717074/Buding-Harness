package request

// PageQuery 通用分页查询参数，可匿名嵌入各模块的列表请求结构体。
type PageQuery struct {
	Page     int `form:"page" json:"page"`
	PageSize int `form:"pageSize" json:"pageSize"`
}
