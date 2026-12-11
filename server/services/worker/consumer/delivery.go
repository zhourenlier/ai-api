package consumer

import (
	"context"
	"fmt"

	"github.com/rabbitmq/amqp091-go"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
)

type DeliveryController struct {
	messaging   *messaging.Client
	metrics     *observability.Metrics
	maxAttempts int
}

func NewDeliveryController(messageClient *messaging.Client, metrics *observability.Metrics, maxAttempts int) *DeliveryController {
	return &DeliveryController{messaging: messageClient, metrics: metrics, maxAttempts: maxAttempts}
}

// Handle applies shutdown, DLQ, and retry policy. The bool indicates
// that the consumer loop should stop after requeueing during shutdown.
func (controller *DeliveryController) Handle(ctx context.Context, delivery amqp091.Delivery, result processResult) (bool, error) {
	if result.err == nil {
		if err := delivery.Ack(false); err != nil {
			return false, fmt.Errorf("ack message: %w", err)
		}
		return false, nil
	}
	if ctx.Err() != nil {
		if err := delivery.Nack(false, true); err != nil {
			return false, fmt.Errorf("requeue message during shutdown: %w", err)
		}
		return true, nil
	}
	if result.permanent || retryCount(delivery.Headers) >= controller.maxAttempts {
		if err := delivery.Nack(false, false); err != nil {
			return false, fmt.Errorf("dead-letter failed message: %w", err)
		}
		controller.metrics.Increment(observability.MessagesDeadLettered)
		return false, nil
	}
	if err := controller.messaging.Retry(ctx, result.event, delivery); err != nil {
		if nackError := delivery.Nack(false, false); nackError != nil {
			return false, fmt.Errorf("retry message: %w; dead-letter fallback: %v", err, nackError)
		}
		controller.metrics.Increment(observability.MessagesDeadLettered)
		return false, nil
	}
	if err := delivery.Ack(false); err != nil {
		return false, fmt.Errorf("ack retried message: %w", err)
	}
	return false, nil
}

func retryCount(headers amqp091.Table) int {
	switch value := headers["x-retry-count"].(type) {
	case int32:
		return int(value)
	case int64:
		return int(value)
	case int:
		return value
	default:
		return 0
	}
}
