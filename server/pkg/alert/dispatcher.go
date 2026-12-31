package alert

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"project.com/conf"
	"project.com/pkg/observability"
)

// Notifier 统一编排告警开关、静默窗口去重、通道发送与 Prometheus 告警指标埋点。
type Notifier struct {
	enabled       bool
	env           string
	silenceWindow time.Duration
	sender        Sender
	dedup         Deduplicator
	metrics       *observability.Metrics
	logger        *slog.Logger
}

// NewNotifier 按配置自动装配企业微信或日志桩告警通知器；Webhook 无效时安全降级为日志桩并记告警日志。
func NewNotifier(cfg *conf.Configs, dedup Deduplicator, metrics *observability.Metrics, logger *slog.Logger) *Notifier {
	if logger == nil {
		logger = slog.Default()
	}
	var alertCfg conf.AlertConfig
	var env string
	var loc *time.Location
	if cfg != nil {
		alertCfg = cfg.Observability.Alert
		env = cfg.Server.Env
		loc = cfg.Analytics.Location()
	}
	var sender Sender = NewLogSender(logger)
	if strings.EqualFold(strings.TrimSpace(alertCfg.Provider), "wecom") && strings.TrimSpace(alertCfg.WeCom.WebhookURL) != "" {
		allowAny := !strings.EqualFold(strings.TrimSpace(env), "prod") && !strings.EqualFold(strings.TrimSpace(env), "production")
		wecom, err := NewWeComSender(alertCfg.WeCom.WebhookURL, alertCfg.WeCom.Timeout, allowAny, loc, alertCfg.WeCom.MentionedMobileList)
		if err != nil {
			logger.Warn("wecom alert sender init failed, fallback to log sender", "error", err)
		} else {
			sender = wecom
		}
	}
	return &Notifier{
		enabled:       alertCfg.IsEnabled(),
		env:           env,
		silenceWindow: alertCfg.SilenceWindow,
		sender:        sender,
		dedup:         dedup,
		metrics:       metrics,
		logger:        logger,
	}
}

// NewCustomNotifier 允许单元测试或特殊场景直接注入自定义 Sender 与静默窗口。
func NewCustomNotifier(enabled bool, env string, silenceWindow time.Duration, sender Sender, dedup Deduplicator, metrics *observability.Metrics, logger *slog.Logger) *Notifier {
	if logger == nil {
		logger = slog.Default()
	}
	if sender == nil {
		sender = NewLogSender(logger)
	}
	return &Notifier{
		enabled:       enabled,
		env:           env,
		silenceWindow: silenceWindow,
		sender:        sender,
		dedup:         dedup,
		metrics:       metrics,
		logger:        logger,
	}
}

// Notify 按告警键执行静默窗口去重并发送告警；返回 true 表示实际触发了发送，false 表示关闭或被静默抑制。
func (n *Notifier) Notify(ctx context.Context, item Alert) (bool, error) {
	if n == nil || !n.enabled {
		return false, nil
	}
	if item.Env == "" {
		item.Env = n.env
	}
	if item.OccurredAt.IsZero() {
		item.OccurredAt = time.Now()
	}
	if n.dedup != nil && item.Key != "" && n.silenceWindow > 0 {
		if !n.dedup.Allow(ctx, item.Key, n.silenceWindow) {
			n.metrics.Increment(observability.AlertSuppressed)
			return false, nil
		}
	}
	if err := n.sender.Send(ctx, item); err != nil {
		n.metrics.Increment(observability.AlertSendFailures)
		n.logger.Error("alert dispatch failed", "alert_key", item.Key, "title", item.Title, "error", err)
		return true, err
	}
	n.metrics.Increment(observability.AlertSent)
	return true, nil
}
