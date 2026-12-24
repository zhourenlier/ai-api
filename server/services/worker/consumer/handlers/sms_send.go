package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/pkg/sms"
	"project.com/services/worker/consumer"
)

// SmsSendHandler 消费独立 sms 队列中的短信下发事件，并委托统一 pkg/sms.Sender 执行发送或日志输出。
type SmsSendHandler struct {
	sender  sms.Sender
	metrics *observability.Metrics
	logger  *slog.Logger
}

// NewSmsSendHandler 创建短信发送队列事件处理器。
func NewSmsSendHandler(sender sms.Sender, metrics *observability.Metrics, logger *slog.Logger) *SmsSendHandler {
	if logger == nil {
		logger = slog.Default()
	}
	if sender == nil {
		sender = sms.NewLogSender(logger, true)
	}
	return &SmsSendHandler{
		sender:  sender,
		metrics: metrics,
		logger:  logger,
	}
}

// EventType 返回该处理器绑定的短信发送事件类型。
func (h *SmsSendHandler) EventType() string {
	return messaging.EventSMSSendRequested
}

// Handle 解析并校验短信载荷，调用底层 Sender.Send；永久错误转入死信队列，瞬时错误交由重试队列重试。
func (h *SmsSendHandler) Handle(ctx context.Context, event messaging.Event) error {
	var payload messaging.SMSSendPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return consumer.Permanent(fmt.Errorf("SMS_PAYLOAD_INVALID: decode sms payload: %w", err))
	}
	phone := strings.TrimSpace(payload.Phone)
	scene := strings.ToLower(strings.TrimSpace(payload.Scene))
	code := strings.TrimSpace(payload.Code)
	if phone == "" || !sharedmodel.IsValidSmsScene(scene) || code == "" {
		return consumer.Permanent(fmt.Errorf("SMS_PAYLOAD_INVALID: phone, valid scene, and code are required"))
	}
	err := h.sender.Send(ctx, sms.Message{
		MessageID:     event.ID,
		ProductID:     event.ProductID,
		ProductKey:    strings.TrimSpace(payload.ProductKey),
		Phone:         phone,
		Scene:         scene,
		Code:          code,
		ExpireSeconds: payload.ExpireSeconds,
	})
	if err != nil {
		if sms.IsPermanent(err) {
			return consumer.Permanent(fmt.Errorf("SMS_PROVIDER_REJECTED: %w", err))
		}
		return fmt.Errorf("SMS_PROVIDER_TRANSIENT_ERROR: %w", err)
	}
	maskedPhone := phone
	if masked := sharedmodel.MaskPhone(&phone); masked != nil {
		maskedPhone = *masked
	}
	h.metrics.Increment(observability.SMSDispatched)
	h.logger.Info("sms.message.processed",
		"message_id", event.ID,
		"product_id", event.ProductID,
		"scene", scene,
		"phone", maskedPhone,
		"correlation_id", event.CorrelationID,
	)
	return nil
}
