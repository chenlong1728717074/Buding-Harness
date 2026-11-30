package api

import (
	"context"
	"time"
)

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

// Echo 演示泛型自动解析接口写法（业务函数完全不耦合 gin.Context）。
func Echo(_ context.Context, req *EchoReq) (EchoResp, error) {
	return EchoResp{
		ID:      req.ID,
		Verbose: req.Verbose,
		Token:   req.Token,
		Message: req.Message,
	}, nil
}
