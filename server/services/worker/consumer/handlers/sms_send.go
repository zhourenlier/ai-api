package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/pkg/sms"
	"project.com/services/worker/consumer"
)

const smsSendLogWriteTimeout = 3 * time.Second

// SMSSendLogInput 描述 Worker 每次投递尝试写入产品子库 sms_send_logs 分区表的脱敏流水载荷。
type SMSSendLogInput struct {
	MessageID         string
	CorrelationID     string
	Phone             string
	Scene             string
	Provider          string
	SignName          string
	TemplateID        string
	Status            int
	RetryCount        int
	DurationMS        int64
	ProviderRequestID string
	ProviderSerialNo  string
	ErrorCode         string
	ErrorMessage      string
	CreatedAt         time.Time
}

// SMSSendStore 定义短信消费处理器读写产品短信覆盖配置与发送流水的窄持久化接口，严禁依赖 data/product 或 Ent。
type SMSSendStore interface {
	LoadProductSMSSetting(ctx context.Context, productID int) (sharedmodel.SMSSetting, error)
	RecordSMSSendLog(ctx context.Context, productID int, input SMSSendLogInput) error
}

// SmsSendHandler 消费独立 sms 队列中的短信下发事件，解析产品/全局签名模板并落盘 sms_send_logs 脱敏流水。
type SmsSendHandler struct {
	sender  sms.Sender
	store   SMSSendStore
	smsCfg  conf.SMS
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

// WithStore 注入产品短信配置与发送流水窄存储接口以及全局默认短信配置，用于签名模板合并与流水落库。
func (h *SmsSendHandler) WithStore(store SMSSendStore, cfg conf.SMS) *SmsSendHandler {
	h.store = store
	h.smsCfg = cfg
	return h
}

// EventType 返回该处理器绑定的短信发送事件类型。
func (h *SmsSendHandler) EventType() string {
	return messaging.EventSMSSendRequested
}

// Handle 解析短信载荷、合并产品与全局签名模板、调用底层 Sender 并使用独立短超时落盘脱敏发送日志。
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
	meta, _ := consumer.DeliveryMetaFromContext(ctx)
	provider := strings.TrimSpace(h.sender.Provider())
	if provider == "" {
		provider = conf.SMSProviderLog
	}

	signName, templateID, loadErr := h.resolveSignAndTemplate(ctx, event.ProductID, scene)
	if loadErr != nil {
		return fmt.Errorf("SMS_SETTING_LOAD_FAILED: %w", loadErr)
	}
	if provider != conf.SMSProviderLog && (signName == "" || templateID == "") {
		h.recordLogSafe(ctx, event.ProductID, SMSSendLogInput{
			MessageID:     event.ID,
			CorrelationID: event.CorrelationID,
			Phone:         phone,
			Scene:         scene,
			Provider:      provider,
			SignName:      signName,
			TemplateID:    templateID,
			Status:        sharedmodel.SMSSendStatusFailed,
			RetryCount:    meta.RetryCount,
			ErrorCode:     "SMS_TEMPLATE_NOT_CONFIGURED",
			ErrorMessage:  "sign_name or template_id is not configured for scene " + scene,
			CreatedAt:     time.Now().UTC(),
		})
		h.metrics.Increment(observability.SMSDispatchedFailures)
		return consumer.Permanent(fmt.Errorf("SMS_TEMPLATE_NOT_CONFIGURED: %w", sms.ErrTemplateNotConfigured))
	}

	started := time.Now()
	sendRes, err := h.sender.Send(ctx, sms.Message{
		MessageID:     event.ID,
		ProductID:     event.ProductID,
		ProductKey:    strings.TrimSpace(payload.ProductKey),
		Phone:         phone,
		Scene:         scene,
		Code:          code,
		ExpireSeconds: payload.ExpireSeconds,
		SignName:      signName,
		TemplateID:    templateID,
	})
	durationMS := time.Since(started).Milliseconds()
	if sendRes.Provider != "" {
		provider = sendRes.Provider
	}
	if err != nil {
		return h.handleSendFailure(ctx, event, smsFailureContext{
			phone:      phone,
			scene:      scene,
			code:       code,
			provider:   provider,
			signName:   signName,
			templateID: templateID,
			meta:       meta,
			durationMS: durationMS,
			err:        err,
		})
	}
	// 关键生产保护：短信已由外部网关成功受理，即便写 sms_send_logs 瞬时失败也绝不返回错误触发重试重复发信。
	h.recordLogSafe(ctx, event.ProductID, SMSSendLogInput{
		MessageID:         event.ID,
		CorrelationID:     event.CorrelationID,
		Phone:             phone,
		Scene:             scene,
		Provider:          provider,
		SignName:          signName,
		TemplateID:        templateID,
		Status:            sharedmodel.SMSSendStatusSent,
		RetryCount:        meta.RetryCount,
		DurationMS:        durationMS,
		ProviderRequestID: sendRes.ProviderRequestID,
		ProviderSerialNo:  sendRes.ProviderSerialNo,
		CreatedAt:         time.Now().UTC(),
	})
	maskedPhone := phone
	if masked := sharedmodel.MaskPhone(&phone); masked != nil {
		maskedPhone = *masked
	}
	h.metrics.Increment(observability.SMSDispatched)
	h.logger.Info("sms.message.processed",
		"message_id", event.ID,
		"product_id", event.ProductID,
		"provider", provider,
		"scene", scene,
		"phone", maskedPhone,
		"retry_count", meta.RetryCount,
		"duration_ms", durationMS,
		"provider_request_id", sendRes.ProviderRequestID,
		"correlation_id", event.CorrelationID,
	)
	return nil
}

type smsFailureContext struct {
	phone      string
	scene      string
	code       string
	provider   string
	signName   string
	templateID string
	meta       consumer.DeliveryMeta
	durationMS int64
	err        error
}

// handleSendFailure 判定本次失败属于重试中或最终失败，脱敏写入 sms_send_logs 并按分级返回永久或瞬时错误。
func (h *SmsSendHandler) handleSendFailure(ctx context.Context, event messaging.Event, fail smsFailureContext) error {
	isPerm := sms.IsPermanent(fail.err)
	status := sharedmodel.SMSSendStatusRetrying
	if isPerm || (fail.meta.MaxAttempts > 0 && fail.meta.RetryCount >= fail.meta.MaxAttempts) {
		status = sharedmodel.SMSSendStatusFailed
	}
	errCode, rawErrMsg, reqID, serialNo := sms.ExtractErrorMeta(fail.err)
	sanitizedMsg := sms.SanitizeErrorMessage(rawErrMsg, fail.code, fail.phone)

	h.recordLogSafe(ctx, event.ProductID, SMSSendLogInput{
		MessageID:         event.ID,
		CorrelationID:     event.CorrelationID,
		Phone:             fail.phone,
		Scene:             fail.scene,
		Provider:          fail.provider,
		SignName:          fail.signName,
		TemplateID:        fail.templateID,
		Status:            status,
		RetryCount:        fail.meta.RetryCount,
		DurationMS:        fail.durationMS,
		ProviderRequestID: reqID,
		ProviderSerialNo:  serialNo,
		ErrorCode:         errCode,
		ErrorMessage:      sanitizedMsg,
		CreatedAt:         time.Now().UTC(),
	})
	h.metrics.Increment(observability.SMSDispatchedFailures)
	if isPerm {
		return consumer.Permanent(fmt.Errorf("SMS_PROVIDER_REJECTED [%s]: %s", errCode, sanitizedMsg))
	}
	return fmt.Errorf("SMS_PROVIDER_TRANSIENT_ERROR [%s]: %s", errCode, sanitizedMsg)
}

// resolveSignAndTemplate 合并产品级覆盖配置与全局默认配置，按优先级计算本次发信的签名与模板编码。
func (h *SmsSendHandler) resolveSignAndTemplate(ctx context.Context, productID int, scene string) (string, string, error) {
	var prodSetting sharedmodel.SMSSetting
	if productID > 0 && h.store != nil {
		loaded, err := h.store.LoadProductSMSSetting(ctx, productID)
		if err != nil {
			return "", "", err
		}
		prodSetting = loaded
	}
	globalScene := h.smsCfg.SceneConfig(scene)
	signName, templateID := sharedmodel.ResolveSMSSignAndTemplate(
		h.smsCfg.SignName,
		globalScene.SignName,
		globalScene.TemplateID,
		prodSetting,
		scene,
	)
	return signName, templateID, nil
}

// recordLogSafe 使用脱离取消信号的 3 秒独立超时上下文写入 sms_send_logs，写失败仅告警与埋点而不阻断 ACK。
func (h *SmsSendHandler) recordLogSafe(ctx context.Context, productID int, input SMSSendLogInput) {
	if productID <= 0 || h.store == nil {
		return
	}
	logCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), smsSendLogWriteTimeout)
	defer cancel()
	if err := h.store.RecordSMSSendLog(logCtx, productID, input); err != nil {
		h.metrics.Increment(observability.SMSSendLogWriteFailures)
		h.logger.Error("sms.send_log.write_failed",
			"message_id", input.MessageID,
			"product_id", productID,
			"provider", input.Provider,
			"scene", input.Scene,
			"status", input.Status,
			"retry_count", input.RetryCount,
			"error", err,
		)
	}
}
