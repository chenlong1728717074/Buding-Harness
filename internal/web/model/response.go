package model

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

// RequestIDKey 是 gin.Context 中保存请求唯一标识的键名。
const RequestIDKey = "request_id"

// Empty 表示无业务数据载荷的空响应体。
type Empty struct{}

// Response 是所有 HTTP 接口统一返回的 JSON 结构。
type Response[T any] struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Data      T      `json:"data,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// APIError 表示可映射为明确 HTTP 状态码和业务错误码的接口错误。
type APIError struct {
	HTTPStatus int
	Code       int
	Message    string
	Err        error
}

func (e *APIError) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *APIError) Unwrap() error {
	return e.Err
}

// NewError 创建自定义业务错误。
func NewError(httpStatus, code int, msg string) *APIError {
	return &APIError{
		HTTPStatus: httpStatus,
		Code:       code,
		Message:    msg,
	}
}

// BadRequest 返回 400 参数错误。
func BadRequest(msg string) *APIError {
	return NewError(http.StatusBadRequest, http.StatusBadRequest, msg)
}

// Unauthorized 返回 401 未认证错误。
func Unauthorized(msg string) *APIError {
	return NewError(http.StatusUnauthorized, http.StatusUnauthorized, msg)
}

// Forbidden 返回 403 无权限错误。
func Forbidden(msg string) *APIError {
	return NewError(http.StatusForbidden, http.StatusForbidden, msg)
}

// NotFound 返回 404 资源不存在错误。
func NotFound(msg string) *APIError {
	return NewError(http.StatusNotFound, http.StatusNotFound, msg)
}

// Internal 返回 500 服务端内部错误（err 仅记录日志，不直接暴露给调用方）。
func Internal(msg string, err error) *APIError {
	return &APIError{
		HTTPStatus: http.StatusInternalServerError,
		Code:       http.StatusInternalServerError,
		Message:    msg,
		Err:        err,
	}
}

// WriteOK 写入统一的成功 JSON 响应。
func WriteOK[T any](c *gin.Context, data T) {
	c.JSON(http.StatusOK, Response[T]{
		Code:      0,
		Message:   "ok",
		Data:      data,
		RequestID: c.GetString(RequestIDKey),
	})
}

// WriteError 将 error 映射为统一的错误 JSON 响应。
func WriteError(c *gin.Context, err error) {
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
			Message:   apiErr.Message,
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
		Code:      http.StatusInternalServerError,
		Message:   "internal server error",
		RequestID: reqID,
	})
}
