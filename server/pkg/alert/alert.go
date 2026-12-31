// Package alert 提供企业微信群机器人主动告警发送、日志降级桩与带静默窗口防风暴的统一调度器。
package alert

import (
	"context"
	"net/url"
	"strings"
	"time"
)

// Severity 定义告警严重级别。
type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityWarning  Severity = "warning"
	SeverityInfo     Severity = "info"
)

// Alert 描述一条待发送的标准化运维告警事件。
type Alert struct {
	Key        string
	Title      string
	Severity   Severity
	Service    string
	Env        string
	Summary    string
	Fields     map[string]string
	OccurredAt time.Time
}

// Sender 定义告警通道发送器的统一抽象接口（支持企业微信与日志桩实现）。
type Sender interface {
	Send(ctx context.Context, item Alert) error
}

// Deduplicator 定义告警静默窗口去重窄接口，避免 pkg/alert 直接耦合具体存储驱动。
type Deduplicator interface {
	Allow(ctx context.Context, alertKey string, window time.Duration) bool
}

// SanitizeWebhookURL 隐藏 Webhook 地址中的敏感 key 查询参数，防止日志泄漏机器人凭证。
func SanitizeWebhookURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return "<invalid-webhook-url>"
	}
	query := parsed.Query()
	for k := range query {
		lower := strings.ToLower(k)
		if lower == "key" || lower == "token" || lower == "secret" || lower == "access_token" {
			query.Set(k, "***")
		}
	}
	parsed.RawQuery = query.Encode()
	return parsed.String()
}
