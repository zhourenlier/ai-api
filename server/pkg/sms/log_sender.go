package sms

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"project.com/conf"
	sharedmodel "project.com/model"
)

// LogSender 是默认短信发送实现：不调用外部短信 HTTP 接口，将验证码输出到结构化日志便于开发联调拿取。
type LogSender struct {
	logger         *slog.Logger
	logCodeEnabled bool
}

// NewLogSender 创建结构化日志短信发送器，logCodeEnabled 控制是否在日志中输出明文验证码。
func NewLogSender(logger *slog.Logger, logCodeEnabled bool) *LogSender {
	if logger == nil {
		logger = slog.Default()
	}
	return &LogSender{
		logger:         logger,
		logCodeEnabled: logCodeEnabled,
	}
}

// Provider 返回日志桩短信通道标识。
func (s *LogSender) Provider() string {
	return conf.SMSProviderLog
}

// Send 校验短信发送必填参数并将验证码下发记录输出到结构化日志；缺失关键参数返回永久错误。
func (s *LogSender) Send(_ context.Context, msg Message) (SendResult, error) {
	phone := strings.TrimSpace(msg.Phone)
	scene := strings.ToLower(strings.TrimSpace(msg.Scene))
	code := strings.TrimSpace(msg.Code)
	if phone == "" || !sharedmodel.IsValidSmsScene(scene) || code == "" {
		return SendResult{}, fmt.Errorf("%w: phone, valid scene, and code are required", ErrInvalidMessage)
	}
	loggedCode := "[MASKED]"
	if s.logCodeEnabled {
		loggedCode = code
	}
	s.logger.Info("sms.code.dispatched",
		"provider", conf.SMSProviderLog,
		"message_id", msg.MessageID,
		"product_id", msg.ProductID,
		"product_key", msg.ProductKey,
		"scene", scene,
		"sign_name", strings.TrimSpace(msg.SignName),
		"template_id", strings.TrimSpace(msg.TemplateID),
		"phone", phone,
		"code", loggedCode,
		"expire_seconds", msg.ExpireSeconds,
	)
	return SendResult{
		Provider:          conf.SMSProviderLog,
		ProviderRequestID: msg.MessageID,
	}, nil
}
