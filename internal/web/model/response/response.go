package response

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

// RequestIDKey 是 gin.Context 中保存请求唯一标识的键名。
const RequestIDKey = "request_id"

// 统一业务响应码。
const (
	CodeSuccess       = 0
	CodeInvalidParams = http.StatusBadRequest
	CodeUnauthorized  = http.StatusUnauthorized
	CodeForbidden     = http.StatusForbidden
	CodeNotFound      = http.StatusNotFound
	CodeInternalError = http.StatusInternalServerError
)

// Empty 表示无业务数据载荷的空响应体。
type Empty struct{}

// Response 是所有 HTTP 接口统一返回的 JSON 结构。
type Response[T any] struct {
	Code      int    `json:"code"`
	Msg       string `json:"msg"`
	Data      T      `json:"data,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// PageResponse 是泛型分页响应结构。
type PageResponse[T any] struct {
	Items     []T   `json:"items"`
	Total     int64 `json:"total"`
	Page      int   `json:"page"`
	PageSize  int   `json:"pageSize"`
	TotalPage int   `json:"totalPage"`
}

// BuildPageResponse 对内存切片执行通用分页切片并构建 PageResponse。
func BuildPageResponse[T any](data []T, page, pageSize int) PageResponse[T] {
	total := len(data)
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}

	start := min((page-1)*pageSize, total)
	end := min(start+pageSize, total)
	items := data[start:end]
	if items == nil {
		items = []T{}
	}

	totalPage := (total + pageSize - 1) / pageSize
	return PageResponse[T]{
		Items:     items,
		Total:     int64(total),
		Page:      page,
		PageSize:  pageSize,
		TotalPage: totalPage,
	}
}

// APIError 表示可映射为明确 HTTP 状态码和业务错误码的接口错误。
type APIError struct {
	HTTPStatus int
	Code       int
	Msg        string
	Err        error
}

func (e *APIError) Error() string {
	if e.Err != nil {
		return e.Msg + ": " + e.Err.Error()
	}
	return e.Msg
}

func (e *APIError) Unwrap() error {
	return e.Err
}

// NewError 创建自定义业务错误。
func NewError(httpStatus, code int, msg string) *APIError {
	return &APIError{
		HTTPStatus: httpStatus,
		Code:       code,
		Msg:        msg,
	}
}

// BadRequest 返回 400 参数错误。
func BadRequest(msg string) *APIError {
	return NewError(http.StatusBadRequest, CodeInvalidParams, msg)
}

// Unauthorized 返回 401 未认证错误。
func Unauthorized(msg string) *APIError {
	return NewError(http.StatusUnauthorized, CodeUnauthorized, msg)
}

// Forbidden 返回 403 无权限错误。
func Forbidden(msg string) *APIError {
	return NewError(http.StatusForbidden, CodeForbidden, msg)
}

// NotFound 返回 404 资源不存在错误。
func NotFound(msg string) *APIError {
	return NewError(http.StatusNotFound, CodeNotFound, msg)
}

// Internal 返回 500 服务端内部错误（内部 err 仅写入 slog，不直接暴露给客户端）。
func Internal(msg string, err error) *APIError {
	return &APIError{
		HTTPStatus: http.StatusInternalServerError,
		Code:       CodeInternalError,
		Msg:        msg,
		Err:        err,
	}
}

// WriteOK 写入带数据载荷的统一成功响应。
func WriteOK[T any](c *gin.Context, data T) {
	c.JSON(http.StatusOK, Response[T]{
		Code:      CodeSuccess,
		Msg:       "ok",
		Data:      data,
		RequestID: c.GetString(RequestIDKey),
	})
}

// WriteOKMsg 写入仅包含提示文案的统一成功响应。
func WriteOKMsg(c *gin.Context, msg string) {
	if msg == "" {
		msg = "ok"
	}
	c.JSON(http.StatusOK, Response[Empty]{
		Code:      CodeSuccess,
		Msg:       msg,
		RequestID: c.GetString(RequestIDKey),
	})
}

// WriteError 将 error 映射为统一的错误 JSON 响应；若流式响应已开始写出则安全跳过。
func WriteError(c *gin.Context, err error) {
	if c.Writer.Written() {
		return
	}

	reqID := c.GetString(RequestIDKey)

	var apiErr *APIError
	if errors.As(err, &apiErr) {
		status := apiErr.HTTPStatus
		if status == 0 {
			status = http.StatusInternalServerError
		}
		if status >= http.StatusInternalServerError && apiErr.Err != nil {
			slog.ErrorContext(c.Request.Context(), "api internal error",
				slog.String("request_id", reqID),
				slog.String("path", c.Request.URL.Path),
				slog.String("error", apiErr.Err.Error()),
			)
		}
		c.JSON(status, Response[any]{
			Code:      apiErr.Code,
			Msg:       apiErr.Msg,
			RequestID: reqID,
		})
		return
	}

	slog.ErrorContext(c.Request.Context(), "unhandled api error",
		slog.String("request_id", reqID),
		slog.String("path", c.Request.URL.Path),
		slog.String("error", err.Error()),
	)
	c.JSON(http.StatusInternalServerError, Response[any]{
		Code:      CodeInternalError,
		Msg:       "internal server error",
		RequestID: reqID,
	})
}

// Status 通用启停状态枚举。
type Status int

const (
	StatusDisabled Status = 0
	StatusEnabled  Status = 1
)

// StatusRequest 通用状态修改请求。
type StatusRequest struct {
	Key    string `json:"key" binding:"required"`
	Status Status `json:"status" binding:"oneof=0 1"`
}
