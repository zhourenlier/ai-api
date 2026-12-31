package alert

import (
	"context"
	"log/slog"
)

// LogSender 是告警系统的默认日志桩实现，适用于未配置企业微信 Webhook 的本地或测试环境。
type LogSender struct {
	logger *slog.Logger
}

// NewLogSender 创建结构化日志告警桩发送器。
func NewLogSender(logger *slog.Logger) *LogSender {
	if logger == nil {
		logger = slog.Default()
	}
	return &LogSender{logger: logger}
}

// Send 将告警事件以结构化 WARN 日志输出，不发起外部网络请求。
func (s *LogSender) Send(_ context.Context, item Alert) error {
	s.logger.Warn("alert.dispatched",
		"alert_key", item.Key,
		"severity", string(item.Severity),
		"service", item.Service,
		"env", item.Env,
		"title", item.Title,
		"summary", item.Summary,
		"fields", item.Fields,
	)
	return nil
}
