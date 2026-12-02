package api

import (
	"Buding-Harness/internal/web/model/response"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

// Validatable 允许请求结构体实现自定义业务校验逻辑，在 binding tag 校验通过后自动执行。
type Validatable interface {
	Validate() error
}

type structSourceMeta struct {
	hasURI     bool
	hasHeader  bool
	hasForm    bool
	hasJSON    bool
	headerTags []string
}

var sourceMetaCache sync.Map // map[reflect.Type]structSourceMeta

func inspectStructMeta(t reflect.Type) structSourceMeta {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return structSourceMeta{}
	}
	if cached, ok := sourceMetaCache.Load(t); ok {
		return cached.(structSourceMeta)
	}

	var meta structSourceMeta
	collectStructMeta(t, &meta)
	sourceMetaCache.Store(t, meta)
	return meta
}

func collectStructMeta(t reflect.Type, meta *structSourceMeta) {
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}

		// 支持匿名嵌套结构体（如公共分页参数、公共租户头等）
		if f.Anonymous {
			ft := f.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				collectStructMeta(ft, meta)
				continue
			}
		}

		if tag := tagName(f.Tag.Get("uri")); tag != "" {
			meta.hasURI = true
		}
		if tag := tagName(f.Tag.Get("header")); tag != "" {
			meta.hasHeader = true
			meta.headerTags = append(meta.headerTags, tag)
		}
		if tag := tagName(f.Tag.Get("form")); tag != "" {
			meta.hasForm = true
		}
		if tag := tagName(f.Tag.Get("json")); tag != "" {
			meta.hasJSON = true
		}
	}
}

func tagName(raw string) string {
	name := strings.TrimSpace(strings.Split(raw, ",")[0])
	if name == "" || name == "-" {
		return ""
	}
	return name
}

// Bind 自动从 URI、Header、Query 和 Body（JSON / Form / Multipart）解析参数到 Req，
// 全部来源填充完成后统一执行一次 binding 校验与自定义 Validate()，
// 避免混用 uri/form/json tag 时因提前触发 required 校验而误报。
func Bind[Req any](c *gin.Context) (*Req, error) {
	var req Req
	t := reflect.TypeOf(req)
	if t == nil {
		return &req, nil
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return &req, nil
	}

	meta := inspectStructMeta(t)

	// 1. Path / URI 参数（tag: uri）
	if meta.hasURI && len(c.Params) > 0 {
		uriMap := make(map[string][]string, len(c.Params))
		for _, p := range c.Params {
			uriMap[p.Key] = []string{p.Value}
		}
		if err := binding.MapFormWithTag(&req, uriMap, "uri"); err != nil {
			return nil, fmt.Errorf("bind uri: %w", err)
		}
	}

	// 2. HTTP Header 参数（tag: header，大小写不敏感）
	if meta.hasHeader {
		headerMap := make(map[string][]string, len(meta.headerTags))
		for _, h := range meta.headerTags {
			if vals := c.Request.Header.Values(h); len(vals) > 0 {
				headerMap[h] = vals
			}
		}
		if err := binding.MapFormWithTag(&req, headerMap, "header"); err != nil {
			return nil, fmt.Errorf("bind header: %w", err)
		}
	}

	// 3. URL Query 参数（tag: form）
	if meta.hasForm && len(c.Request.URL.RawQuery) > 0 {
		if err := binding.MapFormWithTag(&req, c.Request.URL.Query(), "form"); err != nil {
			return nil, fmt.Errorf("bind query: %w", err)
		}
	}

	// 4. Request Body（JSON / x-www-form-urlencoded / multipart/form-data）
	if c.Request.Body != nil && c.Request.Body != http.NoBody {
		ct := c.ContentType()
		switch {
		case ct == binding.MIMEJSON || (ct == "" && meta.hasJSON && c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead):
			if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
				return nil, fmt.Errorf("invalid json body: %w", err)
			}
		case ct == binding.MIMEPOSTForm:
			if err := c.Request.ParseForm(); err != nil {
				return nil, fmt.Errorf("parse form body: %w", err)
			}
			if err := binding.MapFormWithTag(&req, c.Request.PostForm, "form"); err != nil {
				return nil, fmt.Errorf("bind form body: %w", err)
			}
		case ct == binding.MIMEMultipartPOSTForm:
			if err := c.Request.ParseMultipartForm(32 << 20); err != nil {
				return nil, fmt.Errorf("parse multipart body: %w", err)
			}
			if c.Request.MultipartForm != nil {
				if err := binding.MapFormWithTag(&req, c.Request.MultipartForm.Value, "form"); err != nil {
					return nil, fmt.Errorf("bind multipart body: %w", err)
				}
			}
		}
	}

	// 5. 统一执行结构体验证（binding:"required,..."）
	if binding.Validator != nil {
		if err := binding.Validator.ValidateStruct(&req); err != nil {
			return nil, err
		}
	}

	// 6. 可选的自定义业务校验
	if v, ok := any(&req).(Validatable); ok {
		if err := v.Validate(); err != nil {
			return nil, err
		}
	}

	return &req, nil
}

func wrapHandler[Req any, Resp any](
	fn func(c *gin.Context, req *Req) (Resp, error),
	write func(c *gin.Context, resp Resp),
) gin.HandlerFunc {
	return func(c *gin.Context) {
		req, err := Bind[Req](c)
		if err != nil {
			response.WriteError(c, response.BadRequest(formatBindError(err)))
			return
		}

		resp, err := fn(c, req)
		if err != nil {
			response.WriteError(c, err)
			return
		}

		write(c, resp)
	}
}

// Handle 包装带强类型请求和响应的纯业务函数（不耦合 gin.Context）。
func Handle[Req any, Resp any](fn func(ctx context.Context, req *Req) (Resp, error)) gin.HandlerFunc {
	return wrapHandler(func(c *gin.Context, req *Req) (Resp, error) {
		return fn(c.Request.Context(), req)
	}, response.WriteOK[Resp])
}

// HandleMsg 包装只需返回成功文案的操作型接口（如创建、更新、删除）。
func HandleMsg[Req any](fn func(ctx context.Context, req *Req) (string, error)) gin.HandlerFunc {
	return wrapHandler(func(c *gin.Context, req *Req) (string, error) {
		return fn(c.Request.Context(), req)
	}, response.WriteOKMsg)
}

// HandleNoResp 包装无返回数据的操作型接口（如删除），业务函数只需返回 error。
func HandleNoResp[Req any](fn func(ctx context.Context, req *Req) error) gin.HandlerFunc {
	return wrapHandler(func(c *gin.Context, req *Req) (response.Empty, error) {
		return response.Empty{}, fn(c.Request.Context(), req)
	}, response.WriteOK[response.Empty])
}

// HandleWithContext 与 Handle 类似，但透出原生 *gin.Context（适合需访问 Cookie、ClientIP 或认证上下文的接口）。
func HandleWithContext[Req any, Resp any](fn func(c *gin.Context, req *Req) (Resp, error)) gin.HandlerFunc {
	return wrapHandler(fn, response.WriteOK[Resp])
}

// HandleNoReq 用于无入参接口（如健康检查、全局状态查询等），省去定义空请求结构体。
func HandleNoReq[Resp any](fn func(ctx context.Context) (Resp, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		resp, err := fn(c.Request.Context())
		if err != nil {
			response.WriteError(c, err)
			return
		}

		response.WriteOK(c, resp)
	}
}

// StreamWriter 封装纯文本流式输出（适用于日志流、SSE 或分块文本推送）。
type StreamWriter struct {
	ctx    context.Context
	writer gin.ResponseWriter
}

// StartTextStream 设置流式响应头并返回 StreamWriter。
func StartTextStream(c *gin.Context) *StreamWriter {
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Cache-Control", "no-cache, private")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)
	return &StreamWriter{
		ctx:    c.Request.Context(),
		writer: c.Writer,
	}
}

// WriteLine 写入一段文本并立即 Flush；客户端断开时返回错误并记录 slog 调试日志。
func (s *StreamWriter) WriteLine(msg string) error {
	if _, err := s.writer.Write([]byte(msg)); err != nil {
		slog.DebugContext(s.ctx, "stream client disconnected", slog.String("error", err.Error()))
		return err
	}
	s.writer.Flush()
	return nil
}
