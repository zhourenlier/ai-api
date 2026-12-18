package biz

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"project.com/conf"
	"project.com/pkg/messaging"
	"project.com/services/api/model"
)

// SourceEventPublisher 定义推广渠道事件实时与延迟发布的窄接口，底层统一经 messaging.Publisher 落盘失败兜底 Outbox。
type SourceEventPublisher interface {
	Publish(ctx context.Context, event messaging.Event, queueMode, productKey string) error
	PublishDelayed(ctx context.Context, event messaging.Event, queueMode, productKey string, delay time.Duration) error
}

// EventUsecase 负责校验客户端上报的推广渠道事件，并按配置决定实时或延迟投递至 RabbitMQ 异步消费队列。
type EventUsecase struct {
	publisher SourceEventPublisher
	analytics conf.Analytics
}

// NewEventUsecase 创建客户端事件上报业务用例，读取 analytics.event_delays 配置驱动延迟投递。
func NewEventUsecase(publisher SourceEventPublisher, config *conf.Configs) *EventUsecase {
	var analytics conf.Analytics
	if config != nil {
		analytics = config.Analytics
	}
	return &EventUsecase{publisher: publisher, analytics: analytics}
}

// Report 校验事件类型与设备码后封装标准消息信封并异步投递；命中延迟配置（如 online=60s）时走延迟交换机。
func (u *EventUsecase) Report(ctx context.Context, target model.ProductTarget, input model.SourceEventReportInput, requestID string) (model.SourceEventReportResult, error) {
	if !messaging.IsValidSourceEventType(input.EventType) {
		return model.SourceEventReportResult{}, model.NewError(model.ErrorInvalid, "INVALID_EVENT_TYPE", "不支持的事件类型枚举值")
	}
	deviceCode := strings.TrimSpace(input.DeviceCode)
	if deviceCode == "" || len(deviceCode) > 120 {
		return model.SourceEventReportResult{}, model.NewError(model.ErrorInvalid, "DEVICE_CODE_INVALID", "设备标识 X-Device-Code 无效")
	}
	sourceName := strings.TrimSpace(input.Source)
	if len(sourceName) > 120 {
		sourceName = sourceName[:120]
	}
	if u.publisher == nil {
		return model.SourceEventReportResult{}, model.NewError(model.ErrorUnavailable, "EVENT_REPORT_UNAVAILABLE", "事件上报服务暂不可用，请稍后重试")
	}
	payload, err := json.Marshal(messaging.ProductSourceEventPayload{
		Source:     sourceName,
		EventType:  input.EventType,
		DeviceCode: deviceCode,
		Os:         messaging.NormalizeDeviceOs(input.Os),
	})
	if err != nil {
		return model.SourceEventReportResult{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "事件序列化失败", err)
	}
	messageID := uuid.NewString()
	queueMode := target.QueueMode
	if queueMode == "" {
		queueMode = messaging.QueueModeShared
	}
	event := messaging.Event{
		ID:            messageID,
		Type:          messaging.EventProductSourceEventReported,
		Version:       1,
		OccurredAt:    time.Now(),
		CorrelationID: requestID,
		ProductID:     target.ID,
		Payload:       payload,
	}
	delay := u.analytics.EventDelayByKey(messaging.SourceEventTypeName(input.EventType), input.EventType)
	var pubErr error
	if delay > 0 {
		pubErr = u.publisher.PublishDelayed(ctx, event, queueMode, target.Key, delay)
	} else {
		pubErr = u.publisher.Publish(ctx, event, queueMode, target.Key)
	}
	if pubErr != nil {
		return model.SourceEventReportResult{}, model.WrapError(model.ErrorUnavailable, "EVENT_REPORT_UNAVAILABLE", "事件上报服务暂不可用，请稍后重试", pubErr)
	}
	return model.SourceEventReportResult{
		MessageID:  messageID,
		EventType:  input.EventType,
		DeviceCode: deviceCode,
		Accepted:   true,
	}, nil
}
