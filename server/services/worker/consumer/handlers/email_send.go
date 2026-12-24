package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	sharedmodel "project.com/model"
	"project.com/pkg/email"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/services/worker/consumer"
)

// EmailSendHandler 消费独立 email 队列中的邮件下发事件，并委托统一 pkg/email.Sender 执行发送或日志输出。
type EmailSendHandler struct {
	sender  email.Sender
	metrics *observability.Metrics
	logger  *slog.Logger
}

// NewEmailSendHandler 创建邮件发送队列事件处理器。
func NewEmailSendHandler(sender email.Sender, metrics *observability.Metrics, logger *slog.Logger) *EmailSendHandler {
	if logger == nil {
		logger = slog.Default()
	}
	if sender == nil {
		sender = email.NewLogSender(logger, true)
	}
	return &EmailSendHandler{
		sender:  sender,
		metrics: metrics,
		logger:  logger,
	}
}

// EventType 返回该处理器绑定的邮件发送事件类型。
func (h *EmailSendHandler) EventType() string {
	return messaging.EventEmailSendRequested
}

// Handle 解析并校验邮件载荷，调用底层 Sender.Send；永久错误转入死信队列，瞬时错误交由重试队列重试。
func (h *EmailSendHandler) Handle(ctx context.Context, event messaging.Event) error {
	var payload messaging.EmailSendPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return consumer.Permanent(fmt.Errorf("EMAIL_PAYLOAD_INVALID: decode email payload: %w", err))
	}
	addr := strings.ToLower(strings.TrimSpace(payload.Email))
	scene := strings.ToLower(strings.TrimSpace(payload.Scene))
	code := strings.TrimSpace(payload.Code)
	if addr == "" || !sharedmodel.IsValidEmailScene(scene) || code == "" {
		return consumer.Permanent(fmt.Errorf("EMAIL_PAYLOAD_INVALID: email, valid scene, and code are required"))
	}
	err := h.sender.Send(ctx, email.Message{
		MessageID:     event.ID,
		ProductID:     event.ProductID,
		ProductKey:    strings.TrimSpace(payload.ProductKey),
		Email:         addr,
		Scene:         scene,
		Code:          code,
		ExpireSeconds: payload.ExpireSeconds,
	})
	if err != nil {
		if email.IsPermanent(err) {
			return consumer.Permanent(fmt.Errorf("EMAIL_PROVIDER_REJECTED: %w", err))
		}
		return fmt.Errorf("EMAIL_PROVIDER_TRANSIENT_ERROR: %w", err)
	}
	maskedEmail := addr
	if masked := sharedmodel.MaskEmail(&addr); masked != nil {
		maskedEmail = *masked
	}
	h.metrics.Increment(observability.EmailDispatched)
	h.logger.Info("email.message.processed",
		"message_id", event.ID,
		"product_id", event.ProductID,
		"scene", scene,
		"email", maskedEmail,
		"correlation_id", event.CorrelationID,
	)
	return nil
}
