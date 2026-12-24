package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"project.com/pkg/messaging"
)

type EventProcessor struct {
	repository ProcessedMessageRepository
	registry   *Registry
}

// NewEventProcessor 创建事件校验、分发与幂等标记处理器。
func NewEventProcessor(repository ProcessedMessageRepository, registry *Registry) *EventProcessor {
	return &EventProcessor{repository: repository, registry: registry}
}

type processResult struct {
	event     messaging.Event
	err       error
	permanent bool
	code      string
	message   string
	duplicate bool
}

// Process 依次校验事件信封、按事件域自动路由主库幂等或产品子库同事务幂等，并分发对应 Handler。
func (processor *EventProcessor) Process(ctx context.Context, body []byte) processResult {
	var event messaging.Event
	if err := json.Unmarshal(body, &event); err != nil {
		return processResult{event: event, err: fmt.Errorf("decode event: %w", err), permanent: true, code: "INVALID_EVENT"}
	}
	if err := event.Validate(); err != nil {
		return processResult{event: event, err: err, permanent: true, code: "INVALID_EVENT"}
	}
	// 仅 product.* 事件由产品 Handler 在目标产品子库同事务内完成 processed_messages 幂等校验；
	// platform.* 与 sms.* 事件统一由主库 processed_messages 保障跨实例消费幂等。
	useMasterIdempotency := !strings.HasPrefix(event.Type, "product.") && processor.repository != nil
	if useMasterIdempotency {
		processed, err := processor.repository.IsProcessed(ctx, consumerName, event.ID)
		if err != nil {
			return processResult{event: event, err: fmt.Errorf("check message idempotency: %w", err), code: "IDEMPOTENCY_CHECK_FAILED"}
		}
		if processed {
			return processResult{event: event, message: "duplicate message ignored", duplicate: true}
		}
	}
	if err := processor.registry.Handle(ctx, event); err != nil {
		code := "HANDLER_FAILED"
		if errors.Is(err, ErrUnknownEvent) {
			code = "UNKNOWN_EVENT"
		}
		return processResult{event: event, err: err, permanent: IsPermanent(err), code: code}
	}
	if useMasterIdempotency {
		first, err := processor.repository.MarkProcessed(ctx, consumerName, event.ID)
		if err != nil {
			return processResult{event: event, err: fmt.Errorf("mark message processed: %w", err), code: "IDEMPOTENCY_WRITE_FAILED"}
		}
		if !first {
			return processResult{event: event, message: "concurrent duplicate message completed", duplicate: true}
		}
	}
	return processResult{event: event, message: "message processed"}
}
