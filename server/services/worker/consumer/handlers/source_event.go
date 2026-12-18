package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"project.com/pkg/messaging"
	"project.com/services/worker/consumer"
)

// SourceEventRecordInput 描述单条推广渠道闭环事件原子落库与日汇总累加的完整入参。
type SourceEventRecordInput struct {
	ProductID  int
	Consumer   string
	MessageID  string
	SourceName string
	EventType  int
	Os         int
	DeviceCode string
	OccurredAt time.Time
	StatDate   time.Time
	DayStart   time.Time
	DayEnd     time.Time
}

// ProductSourceEventStore 定义在产品子库同事务内完成幂等校验、行锁 PV/UV 累加与明细落库的窄接口。
type ProductSourceEventStore interface {
	RecordSourceEventIdempotent(ctx context.Context, input SourceEventRecordInput) (duplicate bool, resolvedSourceID int, err error)
}

// SourceEventReportedHandler 消费 product.source.event_reported，执行规则归一与统计日切分后原子落盘。
type SourceEventReportedHandler struct {
	store    ProductSourceEventStore
	location *time.Location
	logger   *slog.Logger
}

// NewSourceEventReportedHandler 创建带统计时区的推广渠道闭环事件消费处理器。
func NewSourceEventReportedHandler(store ProductSourceEventStore, location *time.Location, logger *slog.Logger) *SourceEventReportedHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &SourceEventReportedHandler{store: store, location: location, logger: logger}
}

// EventType 返回该处理器绑定的推广渠道事件类型。
func (h *SourceEventReportedHandler) EventType() string {
	return messaging.EventProductSourceEventReported
}

// Handle 校验事件载荷、归一操作系统平台枚举并按配置时区计算统计日窗口后交由窄存储原子落盘。
func (h *SourceEventReportedHandler) Handle(ctx context.Context, event messaging.Event) error {
	if event.ProductID <= 0 {
		return consumer.Permanent(fmt.Errorf("INVALID_EVENT: missing productId"))
	}
	var payload messaging.ProductSourceEventPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return consumer.Permanent(fmt.Errorf("INVALID_EVENT: invalid source event payload"))
	}
	deviceCode := strings.TrimSpace(payload.DeviceCode)
	if !messaging.IsValidSourceEventType(payload.EventType) || deviceCode == "" {
		return consumer.Permanent(fmt.Errorf("INVALID_EVENT: invalid eventType or empty deviceCode"))
	}
	occurredAt := event.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = time.Now()
	}
	osCode := messaging.NormalizeDeviceOs(payload.Os)
	window := ComputeSourceEventDayWindow(occurredAt, h.location)
	duplicate, sourceID, err := h.store.RecordSourceEventIdempotent(ctx, SourceEventRecordInput{
		ProductID:  event.ProductID,
		Consumer:   consumer.ConsumerName,
		MessageID:  event.ID,
		SourceName: strings.TrimSpace(payload.Source),
		EventType:  payload.EventType,
		Os:         osCode,
		DeviceCode: deviceCode,
		OccurredAt: occurredAt,
		StatDate:   window.StatDate,
		DayStart:   window.DayStart,
		DayEnd:     window.DayEnd,
	})
	if err != nil {
		return mapProductTargetError(err)
	}
	h.logger.Info("product.source.event_reported.handled",
		"product_id", event.ProductID,
		"source_id", sourceID,
		"event_type", payload.EventType,
		"os", osCode,
		"stat_date", window.StatDate.Format("2006-01-02"),
		"device_code", deviceCode,
		"message_id", event.ID,
		"duplicate", duplicate,
	)
	return nil
}
