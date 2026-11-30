package api

import (
	"Buding-Harness/internal/web/middleware"
	"context"
	"time"

	"github.com/gin-gonic/gin"
)

// SystemApi 演示“模块自注册 + 泛型自动解析”的标准写法，
// 后续新增 McpApi / SkillsApi 等模块可完全复用此模式。
type SystemApi struct {
	demoMode bool
}

// NewSystemApi 创建系统基础接口模块并向路由组注册。
func NewSystemApi(group *gin.RouterGroup, demoMode bool) *SystemApi {
	a := &SystemApi{demoMode: demoMode}
	a.Register(group)
	return a
}

// Register 注册本模块路由。
func (a *SystemApi) Register(g *gin.RouterGroup) {
	// 示例：POST /api/v1/echo/123?verbose=true  Header: X-Client-Token  Body: {"message":"hello"}
	g.POST("/echo/:id", middleware.DemoBlocker(a.demoMode), Handle(a.Echo))
}

// HealthResp 健康检查响应。
type HealthResp struct {
	Status string `json:"status"`
	Time   string `json:"time"`
}

// Health 返回服务存活状态（演示 HandleNoReq 用法）。
func Health(_ context.Context) (HealthResp, error) {
	return HealthResp{
		Status: "ok",
		Time:   time.Now().Format(time.RFC3339),
	}, nil
}

// EchoReq 演示在一个请求结构体中同时自动解析 URI、Query、Header 和 JSON Body。
type EchoReq struct {
	ID      string `uri:"id" binding:"required"`
	Verbose bool   `form:"verbose"`
	Token   string `header:"X-Client-Token"`
	Message string `json:"message" binding:"required"`
}

// EchoResp Echo 示例接口响应。
type EchoResp struct {
	ID      string `json:"id"`
	Verbose bool   `json:"verbose"`
	Token   string `json:"token,omitempty"`
	Message string `json:"message"`
}

// Echo 演示泛型自动解析接口写法（业务方法完全不耦合 gin.Context）。
func (a *SystemApi) Echo(_ context.Context, req *EchoReq) (EchoResp, error) {
	return EchoResp{
		ID:      req.ID,
		Verbose: req.Verbose,
		Token:   req.Token,
		Message: req.Message,
	}, nil
}
