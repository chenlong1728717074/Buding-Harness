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

// Health 返回服务存活状态。
func Health(_ context.Context) (HealthResp, error) {
	return HealthResp{
		Status: "ok",
		Time:   time.Now().Format(time.RFC3339),
	}, nil
}
