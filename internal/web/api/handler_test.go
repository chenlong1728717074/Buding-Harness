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
	r.POST("/api/v1/echo/:id", api.Handle(api.Echo))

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
	if resp.Code != 0 || resp.RequestID == "" {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.Data.ID != "42" || !resp.Data.Verbose || resp.Data.Token != "secret-token" || resp.Data.Message != "hello slog" {
		t.Fatalf("unexpected bound data: %+v", resp.Data)
	}
}

func TestHandleValidationAndAPIError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/v1/echo/:id", api.Handle(api.Echo))
	r.GET("/api/v1/notfound", api.HandleNoReq(func(_ context.Context) (model.Empty, error) {
		return model.Empty{}, model.NotFound("item not found")
	}))

	// 缺少必填字段 message，应返回 400
	req := httptest.NewRequest(http.MethodPost, "/api/v1/echo/42", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d, body=%s", w.Code, w.Body.String())
	}

	// 业务 APIError 应映射到对应状态码
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/notfound", nil)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d, body=%s", w2.Code, w2.Body.String())
	}
}
