// Package email 提供全系统统一的邮件下发通道抽象、错误分类及默认日志桩实现。
package email

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"project.com/conf"
)

var (
	// ErrInvalidMessage 表示邮件消息缺少必填邮箱、场景或验证码，属于不可重试的永久错误。
	ErrInvalidMessage = errors.New("email message invalid")
	// ErrProviderRejected 表示邮件通道明确拒绝发送（如地址非法或退信黑名单），属于不可重试的永久错误。
	ErrProviderRejected = errors.New("email provider rejected")
)

// Message 描述单条待下发邮件验证码的标准化载荷，供日志桩及未来 SMTP/云邮件网关实现统一消费。
type Message struct {
	MessageID     string
	ProductID     int
	ProductKey    string
	Email         string
	Scene         string
	Code          string
	ExpireSeconds int
}

// Sender 定义统一的底层邮件通道发送接口，预留对接 SMTP / 阿里云邮件推送 / AWS SES 等真实通道。
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// IsPermanent 判断邮件发送错误是否属于不可重试的永久错误（命中时 Worker 将直接转入死信队列）。
func IsPermanent(err error) bool {
	return errors.Is(err, ErrInvalidMessage) || errors.Is(err, ErrProviderRejected)
}

// NewFromConfig 按全局邮件配置构造对应通道的 Sender 实例；支持 log 与 smtp 两种实现。
func NewFromConfig(cfg conf.Email, logger *slog.Logger) Sender {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	switch provider {
	case "", conf.EmailProviderLog:
		return NewLogSender(logger, cfg.IsLogCodeEnabled())
	case conf.EmailProviderSMTP:
		return NewSMTPSender(cfg, logger)
	default:
		if logger != nil {
			logger.Warn("unknown email provider, fallback to log sender", "provider", provider)
		}
		return NewLogSender(logger, cfg.IsLogCodeEnabled())
	}
}
