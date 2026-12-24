package email

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	sharedmodel "project.com/model"
)

// LogSender 是默认邮件发送实现：暂不对接外部 SMTP/HTTP 接口，将验证码输出到结构化日志便于开发联调拿取。
type LogSender struct {
	logger         *slog.Logger
	logCodeEnabled bool
}

// NewLogSender 创建结构化日志邮件发送器，logCodeEnabled 控制是否在日志中输出明文验证码。
func NewLogSender(logger *slog.Logger, logCodeEnabled bool) *LogSender {
	if logger == nil {
		logger = slog.Default()
	}
	return &LogSender{
		logger:         logger,
		logCodeEnabled: logCodeEnabled,
	}
}

// Send 校验邮件发送必填参数并将验证码下发记录输出到结构化日志；缺失关键参数返回永久错误。
func (s *LogSender) Send(_ context.Context, msg Message) error {
	addr := strings.ToLower(strings.TrimSpace(msg.Email))
	scene := strings.ToLower(strings.TrimSpace(msg.Scene))
	code := strings.TrimSpace(msg.Code)
	if addr == "" || !sharedmodel.IsValidEmailScene(scene) || code == "" {
		return fmt.Errorf("%w: email, valid scene, and code are required", ErrInvalidMessage)
	}
	loggedCode := "[MASKED]"
	if s.logCodeEnabled {
		loggedCode = code
	}
	s.logger.Info("email.code.dispatched",
		"provider", "log",
		"message_id", msg.MessageID,
		"product_id", msg.ProductID,
		"product_key", msg.ProductKey,
		"scene", scene,
		"email", addr,
		"code", loggedCode,
		"expire_seconds", msg.ExpireSeconds,
	)
	return nil
}
