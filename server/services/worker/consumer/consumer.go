// Package consumer 负责 RabbitMQ 消息消费循环、事件校验分发、幂等控制与重试/死信投递策略。
package consumer

import (
	"context"
	"log/slog"

	"github.com/rabbitmq/amqp091-go"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
)

// ConsumerName 标识默认 Worker 消费端幂等记录名称，供引擎与各业务处理器共享。
const ConsumerName = "project.worker"

const consumerName = ConsumerName

// Consumer 驱动单个工作队列的消费循环，协调事件处理器、日志观测与确认策略。
type Consumer struct {
	messaging *messaging.Client
	queueName string
	qos       int
	processor *EventProcessor
	delivery  *DeliveryController
	logger    *slog.Logger
	metrics   *observability.Metrics
}

// NewConsumer 创建兼容默认队列的消费者，供既有单元测试与单队列场景使用。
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

// NewQueueConsumer 按队列规格创建绑定专属重试队列与 Outbox 兜底能力的独立消费者。
func NewQueueConsumer(spec messaging.QueueSpec, repository ProcessedMessageRepository, messageClient *messaging.Client, retryPublisher RetryPublisher, registry *Registry, logger *slog.Logger, metrics *observability.Metrics) *Consumer {
	if logger == nil {
		logger = slog.Default()
	}
	if metrics == nil {
		metrics = observability.NewMetrics()
	}
	delayedEnabled := messageClient != nil && messageClient.Topology().DelayedExchangeEnabled
	return &Consumer{
		messaging: messageClient,
		queueName: spec.WorkQueue,
		qos:       spec.QoS,
		processor: NewEventProcessor(repository, registry),
		delivery:  NewSpecDeliveryController(spec, retryPublisher, delayedEnabled, metrics),
		logger:    logger,
		metrics:   metrics,
	}
}

// Run 打开队列消费流并持续处理投递消息，直到上下文取消或通道关闭。
func (consumer *Consumer) Run(ctx context.Context) error {
	var deliveries <-chan amqp091.Delivery
	var err error
	if consumer.queueName != "" {
		deliveries, err = consumer.messaging.ConsumeQueue(ctx, consumer.queueName, consumer.qos)
	} else {
		deliveries, err = consumer.messaging.Consume(ctx)
	}
	if err != nil {
		return err
	}
	for delivery := range deliveries {
		deliveryCtx := WithDeliveryMeta(ctx, DeliveryMeta{
			RetryCount:  retryCount(delivery.Headers),
			MaxAttempts: consumer.delivery.maxAttempts,
		})
		if tp := headerTraceparent(delivery.Headers); tp != "" {
			if tc, ok := observability.ParseTraceparent(tp); ok {
				deliveryCtx = observability.WithTraceContext(deliveryCtx, tc)
			}
		}
		result := consumer.processor.Process(deliveryCtx, delivery.Body)
		consumer.observe(deliveryCtx, delivery, result)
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

// ProcessedMessageRepository 定义主库或测试用幂等存储的窄接口。
type ProcessedMessageRepository interface {
	IsProcessed(context.Context, string, string) (bool, error)
	MarkProcessed(context.Context, string, string) (bool, error)
}

// headerTraceparent 从 AMQP 消息头提取 W3C traceparent 字符串。
func headerTraceparent(headers amqp091.Table) string {
	if headers == nil {
		return ""
	}
	switch v := headers[observability.TraceparentHeader].(type) {
	case string:
		return v
	case []byte:
		return string(v)
	default:
		return ""
	}
}

// observe 记录消息处理结果的结构化流程日志并更新进程指标。
func (consumer *Consumer) observe(ctx context.Context, delivery amqp091.Delivery, result processResult) {
	traceID := observability.TraceIDFromContext(ctx)
	if result.err != nil {
		consumer.metrics.Increment(observability.MessageProcessingFailure)
		consumer.logger.Error("message processing failed",
			"queue", consumer.queueName,
			"message_id", result.event.ID,
			"event_type", result.event.Type,
			"product_id", result.event.ProductID,
			"correlation_id", result.event.CorrelationID,
			"trace_id", traceID,
			"retry_count", retryCount(delivery.Headers),
			"result", "failure",
			"code", result.code,
			"error", result.err,
		)
		return
	}
	outcome, code := "success", "OK"
	metric := observability.MessagesProcessed
	if result.duplicate {
		outcome, code, metric = "duplicate", "DUPLICATE_MESSAGE", observability.MessagesDuplicate
	}
	consumer.metrics.Increment(metric)
	consumer.logger.Info(result.message,
		"queue", consumer.queueName,
		"message_id", result.event.ID,
		"event_type", result.event.Type,
		"product_id", result.event.ProductID,
		"correlation_id", result.event.CorrelationID,
		"trace_id", traceID,
		"result", outcome,
		"code", code,
	)
}
