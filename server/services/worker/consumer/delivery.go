package consumer

import (
	"context"
	"fmt"

	"github.com/rabbitmq/amqp091-go"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
)

// RetryPublisher 定义将失败消息投递至专属重试队列（失败时自动转主库 Outbox）的窄接口。
type RetryPublisher interface {
	RetryToQueue(ctx context.Context, retryQueue string, event messaging.Event, delivery amqp091.Delivery) error
}

// DeliveryController 封装单条消息消费完成后的 ACK、关闭重排、专属重试（含 Outbox 兜底）与死信决策。
type DeliveryController struct {
	messaging      *messaging.Client
	retryPublisher RetryPublisher
	retryQueue     string
	metrics        *observability.Metrics
	maxAttempts    int
}

// NewDeliveryController 创建兼容默认重试队列的投递控制器，供现有测试与单队列模式使用。
func NewDeliveryController(messageClient *messaging.Client, metrics *observability.Metrics, maxAttempts int) *DeliveryController {
	return &DeliveryController{messaging: messageClient, metrics: metrics, maxAttempts: maxAttempts}
}

// NewQueueDeliveryController 创建绑定指定工作队列专属重试队列与 Outbox 兜底能力的投递控制器。
func NewQueueDeliveryController(retryPublisher RetryPublisher, retryQueue string, metrics *observability.Metrics, maxAttempts int) *DeliveryController {
	return &DeliveryController{
		retryPublisher: retryPublisher,
		retryQueue:     retryQueue,
		metrics:        metrics,
		maxAttempts:    maxAttempts,
	}
}

// Handle 按处理结果执行确认策略；返回 true 表示收到关闭信号并已将消息重排，消费循环应停止。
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
	if controller.retryPublisher != nil && controller.retryQueue != "" {
		if err := controller.retryPublisher.RetryToQueue(ctx, controller.retryQueue, result.event, delivery); err != nil {
			// 重试投递与主库 Outbox 同时失败时退回原队列，确保消息不丢失。
			if nackErr := delivery.Nack(false, true); nackErr != nil {
				return false, fmt.Errorf("retry fallback failed: %w; requeue failed: %v", err, nackErr)
			}
			return false, nil
		}
		if err := delivery.Ack(false); err != nil {
			return false, fmt.Errorf("ack retried message: %w", err)
		}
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

// retryCount 读取投递 Header 中的累计重试次数。
func retryCount(headers amqp091.Table) int {
	switch value := headers["x-retry-count"].(type) {
	case int32:
		return int(value)
	case int64:
		return int(value)
	case int:
		return value
	case float64:
		return int(value)
	default:
		return 0
	}
}
