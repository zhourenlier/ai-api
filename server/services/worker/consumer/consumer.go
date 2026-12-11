package consumer

import (
	"context"
	"log/slog"

	"github.com/rabbitmq/amqp091-go"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
)

const consumerName = "project.worker"

type Consumer struct {
	messaging *messaging.Client
	processor *EventProcessor
	delivery  *DeliveryController
	logger    *slog.Logger
	metrics   *observability.Metrics
}

// NewConsumer creates the consumption loop while keeping event processing and
// delivery policy in independently testable collaborators.
func NewConsumer(repository ProcessedMessageRepository, messageClient *messaging.Client, registry *Registry, logger *slog.Logger, metrics *observability.Metrics, maxAttempts int) *Consumer {
	if logger == nil {
		logger = slog.Default()
	}
	if metrics == nil {
		metrics = observability.NewMetrics()
	}
	return &Consumer{
		messaging: messageClient,
		processor: NewEventProcessor(repository, registry),
		delivery:  NewDeliveryController(messageClient, metrics, maxAttempts),
		logger:    logger,
		metrics:   metrics,
	}
}

// Run consumes deliveries and delegates processing and ACK/NACK policy.
func (consumer *Consumer) Run(ctx context.Context) error {
	deliveries, err := consumer.messaging.Consume(ctx)
	if err != nil {
		return err
	}
	for delivery := range deliveries {
		result := consumer.processor.Process(ctx, delivery.Body)
		consumer.observe(delivery, result)
		stop, err := consumer.delivery.Handle(ctx, delivery, result)
		if err != nil {
			return err
		}
		if stop {
			return nil
		}
	}
	return nil
}

type ProcessedMessageRepository interface {
	IsProcessed(context.Context, string, string) (bool, error)
	MarkProcessed(context.Context, string, string) (bool, error)
}

// observe 保留既有事件结果日志和计数器，确认策略单独执行。
func (consumer *Consumer) observe(delivery amqp091.Delivery, result processResult) {
	if result.err != nil {
		consumer.metrics.Increment(observability.MessageProcessingFailure)
		consumer.logger.Error("message processing failed", "message_id", result.event.ID, "event_type", result.event.Type, "correlation_id", result.event.CorrelationID, "retry_count", retryCount(delivery.Headers), "result", "failure", "code", result.code, "error", result.err)
		return
	}
	outcome, code := "success", "OK"
	metric := observability.MessagesProcessed
	if result.duplicate {
		outcome, code, metric = "duplicate", "DUPLICATE_MESSAGE", observability.MessagesDuplicate
	}
	consumer.metrics.Increment(metric)
	consumer.logger.Info(result.message, "message_id", result.event.ID, "event_type", result.event.Type, "correlation_id", result.event.CorrelationID, "result", outcome, "code", code)
}
