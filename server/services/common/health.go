package common

import "project.com/conf"

// Health 向 HTTP 健康检查路由提供进程无关的服务标识。
type Health struct{ service string }

// NewHealth 按当前服务配置构造健康检查对象。
func NewHealth(config *conf.Configs) *Health { return &Health{service: config.Server.Service} }

// Service 返回当前运行服务的名称（如 api 或 admin）。
func (h *Health) Service() string { return h.service }
