package api_test

import (
	"Buding-Harness/internal/web/api"
	"Buding-Harness/internal/web/middleware"
	"Buding-Harness/internal/web/model"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestHandleMultiSourceBindAndResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.RequestID())
	api.NewSystemApi(r.Group("/api/v1"), false)

	body := bytes.NewBufferString(`{"message":"hello slog"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/echo/42?verbose=true", body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client-Token", "secret-token")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d, body=%s", w.Code, w.Body.String())
	}

	var resp model.Response[api.EchoResp]
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response failed: %v", err)
	}
	if resp.Code != model.CodeSuccess || resp.RequestID == "" {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.Data.ID != "42" || !resp.Data.Verbose || resp.Data.Token != "secret-token" || resp.Data.Message != "hello slog" {
		t.Fatalf("unexpected bound data: %+v", resp.Data)
	}
}

func TestHandleMsgValidationAndAPIError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api.NewSystemApi(r.Group("/api/v1"), false)

	type deleteReq struct {
		ID string `uri:"id" binding:"required"`
	}
	r.DELETE("/api/v1/items/:id", api.HandleMsg(func(_ context.Context, req *deleteReq) (string, error) {
		if req.ID == "404" {
			return "", model.NotFound("item not found")
		}
		return "删除成功", nil
	}))

	// 1. 缺少必填字段 message，应返回 400
	req := httptest.NewRequest(http.MethodPost, "/api/v1/echo/42", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d, body=%s", w.Code, w.Body.String())
	}

	// 2. HandleMsg 正常返回自定义提示文案
	req2 := httptest.NewRequest(http.MethodDelete, "/api/v1/items/1", nil)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d, body=%s", w2.Code, w2.Body.String())
	}

	// 3. 业务 APIError 应映射到 404
	req3 := httptest.NewRequest(http.MethodDelete, "/api/v1/items/404", nil)
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d, body=%s", w3.Code, w3.Body.String())
	}
}

func TestBuildPageResponse(t *testing.T) {
	page := model.BuildPageResponse([]int{1, 2, 3, 4, 5}, 2, 2)
	if page.Total != 5 || page.TotalPage != 3 || len(page.Items) != 2 || page.Items[0] != 3 {
		t.Fatalf("unexpected page response: %+v", page)
	}
}
