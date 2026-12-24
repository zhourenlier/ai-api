// Package sms 提供全系统统一的短信下发通道抽象、错误分类及默认日志桩实现。
package sms

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"project.com/conf"
)

var (
	// ErrInvalidMessage 表示短信消息缺少必填手机号、场景或验证码，属于不可重试的永久错误。
	ErrInvalidMessage = errors.New("sms message invalid")
	// ErrProviderRejected 表示短信通道明确拒绝发送（如空号、签名/模板非法），属于不可重试的永久错误。
	ErrProviderRejected = errors.New("sms provider rejected")
)

// Message 描述单条待下发短信的标准化载荷，供日志桩及未来云短信网关实现统一消费。
type Message struct {
	MessageID     string
	ProductID     int
	ProductKey    string
	Phone         string
	Scene         string
	Code          string
	ExpireSeconds int
}

// Sender 定义统一的底层短信通道发送接口，预留对接阿里云/腾讯云/火山引擎等真实短信网关。
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// IsPermanent 判断短信发送错误是否属于不可重试的永久错误（命中时 Worker 将直接转入死信队列）。
func IsPermanent(err error) bool {
	return errors.Is(err, ErrInvalidMessage) || errors.Is(err, ErrProviderRejected)
}

// NewFromConfig 按全局短信配置构造对应通道的 Sender 实例；当前默认返回 LogSender。
func NewFromConfig(cfg conf.SMS, logger *slog.Logger) Sender {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	switch provider {
	case "", conf.SMSProviderLog:
		return NewLogSender(logger, cfg.IsLogCodeEnabled())
	default:
		if logger != nil {
			logger.Warn("unknown sms provider, fallback to log sender", "provider", provider)
		}
		return NewLogSender(logger, cfg.IsLogCodeEnabled())
	}
}
