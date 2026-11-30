package api

import (
	"Buding-Harness/internal/web/model"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

	// 2. HTTP Header 参数（tag: header，按大小写不敏感方式提取）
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

// Handle 将带强类型请求和响应的纯业务函数包装为 gin.HandlerFunc，
// 自动完成多源参数解析、校验以及统一 JSON 响应/错误输出。
func Handle[Req any, Resp any](fn func(ctx context.Context, req *Req) (Resp, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		req, err := Bind[Req](c)
		if err != nil {
			model.WriteError(c, model.BadRequest(err.Error()))
			return
		}

		resp, err := fn(c.Request.Context(), req)
		if err != nil {
			model.WriteError(c, err)
			return
		}

		model.WriteOK(c, resp)
	}
}

// HandleWithContext 与 Handle 类似，但透出原生 *gin.Context，
// 适合需要读写 Cookie、ClientIP 或自定义响应头的接口。
func HandleWithContext[Req any, Resp any](fn func(c *gin.Context, req *Req) (Resp, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		req, err := Bind[Req](c)
		if err != nil {
			model.WriteError(c, model.BadRequest(err.Error()))
			return
		}

		resp, err := fn(c, req)
		if err != nil {
			model.WriteError(c, err)
			return
		}

		model.WriteOK(c, resp)
	}
}

// HandleNoReq 用于无入参接口（如健康检查、全局状态查询等），省去定义空请求结构体。
func HandleNoReq[Resp any](fn func(ctx context.Context) (Resp, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		resp, err := fn(c.Request.Context())
		if err != nil {
			model.WriteError(c, err)
			return
		}

		model.WriteOK(c, resp)
	}
}
