// Package handler 节假日的 HTTP API：解析 date 查询参数、调用 service、输出统一响应。
package handler

import "github.com/kzw200015/holiday-api/internal/holiday/service"

// Handler 节假日接口处理器，具体接口在 holiday.go。
type Handler struct {
	svc *service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}
