package consumer

import (
	"context"
	"fmt"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
)

// deliveryMetaCtxKey 为包私有上下文键类型，用于向业务 Handler 安全透传当前消息重试元数据。
type deliveryMetaCtxKey struct{}

// DeliveryMeta 描述当前投递消息的累计重试次数与队列重试上限，供下游记录状态机使用。
type DeliveryMeta struct {
	RetryCount  int
	MaxAttempts int
}

// WithDeliveryMeta 将消息投递元数据注入上下文供事件处理器读取。
func WithDeliveryMeta(ctx context.Context, meta DeliveryMeta) context.Context {
	return context.WithValue(ctx, deliveryMetaCtxKey{}, meta)
}

// DeliveryMetaFromContext 从上下文中读取当前投递消息的重试元数据。
func DeliveryMetaFromContext(ctx context.Context) (DeliveryMeta, bool) {
	if ctx == nil {
		return DeliveryMeta{}, false
	}
	meta, ok := ctx.Value(deliveryMetaCtxKey{}).(DeliveryMeta)
	return meta, ok
}

// RetryPublisher 定义将失败消息投递至专属重试队列（失败时自动转主库 Outbox）的窄接口。
type RetryPublisher interface {
	RetryToQueue(ctx context.Context, retryQueue string, event messaging.Event, delivery amqp091.Delivery) error
}

// DelayedRetryPublisher 定义在开启延迟交换机时按退避时长重投失败消息的可选扩展接口。
type DelayedRetryPublisher interface {
	RetryDelayed(ctx context.Context, event messaging.Event, delivery amqp091.Delivery, delay time.Duration) error
}

// DeliveryController 封装单条消息消费完成后的 ACK、关闭重排、专属/阶梯重试（含 Outbox 兜底）与死信决策。
type DeliveryController struct {
	messaging      *messaging.Client
	retryPublisher RetryPublisher
	retryQueue     string
	queueSpec      *messaging.QueueSpec
	delayedEnabled bool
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

// NewSpecDeliveryController 按完整队列拓扑规格创建支持阶梯指数退避与可选延迟交换机的投递控制器。
func NewSpecDeliveryController(spec messaging.QueueSpec, retryPublisher RetryPublisher, delayedEnabled bool, metrics *observability.Metrics) *DeliveryController {
	specCopy := spec
	return &DeliveryController{
		retryPublisher: retryPublisher,
		retryQueue:     spec.RetryQueue,
		queueSpec:      &specCopy,
		delayedEnabled: delayedEnabled,
		metrics:        metrics,
		maxAttempts:    spec.MaxAttempts,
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
		if err := controller.publishRetry(ctx, result.event, delivery); err != nil {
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

// publishRetry 按队列拓扑选择延迟交换机退避或阶梯 TTL 重试队列投递失败消息。
func (controller *DeliveryController) publishRetry(ctx context.Context, event messaging.Event, delivery amqp091.Delivery) error {
	attempt := retryCount(delivery.Headers)
	targetQueue := controller.retryQueue
	var delay time.Duration
	if controller.queueSpec != nil {
		targetQueue, delay = controller.queueSpec.RetryTierForAttempt(attempt)
	}
	if controller.delayedEnabled && delay > 0 {
		if delayedPub, ok := controller.retryPublisher.(DelayedRetryPublisher); ok {
			return delayedPub.RetryDelayed(ctx, event, delivery, delay)
		}
	}
	return controller.retryPublisher.RetryToQueue(ctx, targetQueue, event, delivery)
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
