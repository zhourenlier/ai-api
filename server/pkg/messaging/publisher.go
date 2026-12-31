package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/rabbitmq/amqp091-go"
	sharedmodel "project.com/model"
	"project.com/pkg/observability"
)

const (
	// OutboxSourcePublish 标识业务事务提交后直连发布失败转入的 Outbox 记录。
	OutboxSourcePublish = sharedmodel.OutboxSourcePublish
	// OutboxSourceRetry 标识消费者投入重试队列失败转入的 Outbox 记录。
	OutboxSourceRetry = sharedmodel.OutboxSourceRetry
)

// FailedMessage 描述需要写入主库唯一 outbox_events 表的失败兜底消息载荷。
type FailedMessage struct {
	MessageID  string
	EventType  string
	ProductID  *int
	Exchange   string
	RoutingKey string
	Headers    string
	Body       string
	Source     string
	LastError  string
}

// FailedMessageStore 定义失败兜底 Outbox 的窄持久化接口，保持 pkg/messaging 零 Ent 依赖。
type FailedMessageStore interface {
	SaveFailedMessage(ctx context.Context, msg FailedMessage) error
}

// EventPublisher 定义跨业务服务通用的实时与延迟消息发布窄接口，任意新业务域可直接依赖。
type EventPublisher interface {
	Publish(ctx context.Context, event Event, queueMode, productKey string) error
	PublishDelayed(ctx context.Context, event Event, queueMode, productKey string, delay time.Duration) error
}

// PublishOptions 封装单次消息发布所需的队列模式、产品标识与可选延迟时长。
type PublishOptions struct {
	QueueMode  string
	ProductKey string
	Delay      time.Duration
}

// Publisher 是全系统唯一允许业务层与消费层调用的消息发布入口：
// 正常情况直连 RabbitMQ 并等待确认（支持实时与 x-delay 延迟发布）；失败时自动写入主库 Outbox。
type Publisher struct {
	client          *Client
	exchange        string
	delayedExchange string
	store           FailedMessageStore
	logger          *slog.Logger
	metrics         *observability.Metrics
}

// NewPublisher 创建带主库失败兜底 Outbox 能力的统一消息发布器。
func NewPublisher(client *Client, store FailedMessageStore, logger *slog.Logger, metrics *observability.Metrics) *Publisher {
	if logger == nil {
		logger = slog.Default()
	}
	if metrics == nil {
		metrics = observability.NewMetrics()
	}
	exchange := ExchangeName("")
	delayedExchange := DelayedExchangeName("")
	if client != nil && client.exchange != "" {
		exchange = client.exchange
	}
	if client != nil && client.delayedExchange != "" {
		delayedExchange = client.delayedExchange
	}
	return &Publisher{
		client:          client,
		exchange:        exchange,
		delayedExchange: delayedExchange,
		store:           store,
		logger:          logger,
		metrics:         metrics,
	}
}

// SetPrefix 按配置的 rabbitmq.prefix 设置兜底交换机名称，确保启动期 RabbitMQ 不可用时 Outbox 仍记录正确交换机。
func (p *Publisher) SetPrefix(prefix string) *Publisher {
	p.exchange = ExchangeName(prefix)
	p.delayedExchange = DelayedExchangeName(prefix)
	return p
}

// Publish 校验事件并按队列模式生成路由键实时直连发布；确认失败时自动写入主库 Outbox 并返回 nil。
func (p *Publisher) Publish(ctx context.Context, event Event, queueMode, productKey string) error {
	return p.PublishWithOptions(ctx, event, PublishOptions{
		QueueMode:  queueMode,
		ProductKey: productKey,
	})
}

// PublishDelayed 按指定延迟时长将事件发布到 x-delayed-message 延迟交换机（delay<=0 自动退化为实时发布）。
func (p *Publisher) PublishDelayed(ctx context.Context, event Event, queueMode, productKey string, delay time.Duration) error {
	return p.PublishWithOptions(ctx, event, PublishOptions{
		QueueMode:  queueMode,
		ProductKey: productKey,
		Delay:      delay,
	})
}

// PublishWithOptions 是全系统统一的实时/延迟消息发布实现，自动处理路由键、延迟头与失败兜底 Outbox。
func (p *Publisher) PublishWithOptions(ctx context.Context, event Event, opts PublishOptions) error {
	if err := event.Validate(); err != nil {
		return err
	}
	if opts.Delay > MaxDelayDuration {
		return fmt.Errorf("delay duration %s exceeds max limit %s", opts.Delay, MaxDelayDuration)
	}
	routingKey, err := BuildRoutingKey(event.Type, opts.QueueMode, opts.ProductKey)
	if err != nil {
		return err
	}
	isDelayed := opts.Delay > 0
	var extraHeaders amqp091.Table
	if isDelayed {
		extraHeaders = amqp091.Table{HeaderDelay: int64(opts.Delay.Milliseconds())}
	}
	if tp := observability.TraceparentFromContext(ctx); tp != "" {
		if extraHeaders == nil {
			extraHeaders = amqp091.Table{}
		}
		extraHeaders[observability.TraceparentHeader] = tp
	}
	targetExchange := p.exchange
	if isDelayed {
		targetExchange = p.delayedExchange
	}
	if p.client != nil {
		var pubErr error
		if isDelayed {
			targetExchange = p.client.delayedExchange
			pubErr = p.client.PublishDelayedWithRoutingKey(ctx, event, routingKey, opts.Delay)
		} else {
			targetExchange = p.client.exchange
			pubErr = p.client.PublishWithRoutingKey(ctx, event, routingKey)
		}
		if pubErr == nil {
			return nil
		}
		return p.fallbackToOutbox(ctx, outboxFallbackInput{
			event:      event,
			exchange:   targetExchange,
			routingKey: routingKey,
			headers:    mergeEventHeaders(event, extraHeaders),
			source:     OutboxSourcePublish,
			cause:      pubErr,
		})
	}
	return p.fallbackToOutbox(ctx, outboxFallbackInput{
		event:      event,
		exchange:   targetExchange,
		routingKey: routingKey,
		headers:    mergeEventHeaders(event, extraHeaders),
		source:     OutboxSourcePublish,
		cause:      fmt.Errorf("rabbitmq client unavailable"),
	})
}

// RetryToQueue 将消费失败消息投递至指定工作队列的专属重试队列；失败时写入主库 Outbox 以便消费端安全 ACK 原消息。
// 若写入 Outbox 也失败则返回错误，交由消费端将原消息退回队列不丢失。
func (p *Publisher) RetryToQueue(ctx context.Context, retryQueue string, event Event, delivery amqp091.Delivery) error {
	if p.client != nil {
		if retryErr := p.client.RetryToQueue(ctx, retryQueue, event, delivery); retryErr == nil {
			return nil
		} else {
			headers := cloneHeaders(delivery.Headers)
			delete(headers, HeaderDelay)
			headers["x-retry-count"] = int32(retryCount(headers) + 1)
			if event.ProductID > 0 {
				headers["x-product-id"] = int64(event.ProductID)
			}
			return p.fallbackToOutbox(ctx, outboxFallbackInput{
				event:      event,
				routingKey: retryQueue,
				headers:    headers,
				rawBody:    delivery.Body,
				source:     OutboxSourceRetry,
				cause:      retryErr,
			})
		}
	}
	headers := cloneHeaders(delivery.Headers)
	delete(headers, HeaderDelay)
	headers["x-retry-count"] = int32(retryCount(headers) + 1)
	return p.fallbackToOutbox(ctx, outboxFallbackInput{
		event:      event,
		routingKey: retryQueue,
		headers:    headers,
		rawBody:    delivery.Body,
		source:     OutboxSourceRetry,
		cause:      fmt.Errorf("rabbitmq client unavailable"),
	})
}

// RetryDelayed 通过延迟交换机按指数退避时长重投失败消息，确认失败时自动落盘主库 Outbox 兜底。
func (p *Publisher) RetryDelayed(ctx context.Context, event Event, delivery amqp091.Delivery, delay time.Duration) error {
	if delay <= 0 {
		delay = time.Second
	}
	if delay > MaxDelayDuration {
		delay = MaxDelayDuration
	}
	routingKey := delivery.RoutingKey
	if routingKey == "" {
		routingKey = event.Type
	}
	if p.client != nil {
		if retryErr := p.client.RetryDelayed(ctx, event, delivery, delay); retryErr == nil {
			return nil
		} else {
			headers := cloneHeaders(delivery.Headers)
			headers["x-retry-count"] = int32(retryCount(headers) + 1)
			headers[HeaderDelay] = int64(delay.Milliseconds())
			if event.ProductID > 0 {
				headers["x-product-id"] = int64(event.ProductID)
			}
			return p.fallbackToOutbox(ctx, outboxFallbackInput{
				event:      event,
				exchange:   p.delayedExchange,
				routingKey: routingKey,
				headers:    headers,
				rawBody:    delivery.Body,
				source:     OutboxSourceRetry,
				cause:      retryErr,
			})
		}
	}
	headers := cloneHeaders(delivery.Headers)
	headers["x-retry-count"] = int32(retryCount(headers) + 1)
	headers[HeaderDelay] = int64(delay.Milliseconds())
	return p.fallbackToOutbox(ctx, outboxFallbackInput{
		event:      event,
		exchange:   p.delayedExchange,
		routingKey: routingKey,
		headers:    headers,
		rawBody:    delivery.Body,
		source:     OutboxSourceRetry,
		cause:      fmt.Errorf("rabbitmq client unavailable"),
	})
}

type outboxFallbackInput struct {
	event      Event
	exchange   string
	routingKey string
	headers    amqp091.Table
	rawBody    []byte
	source     string
	cause      error
}

// fallbackToOutbox 将发布或重试失败的消息写入主库 Outbox 并记录结构化日志与指标。
func (p *Publisher) fallbackToOutbox(ctx context.Context, input outboxFallbackInput) error {
	if p.store == nil {
		p.metrics.Increment(observability.OutboxWriteFailures)
		p.logger.Error("outbox fallback unavailable",
			"message_id", input.event.ID,
			"event_type", input.event.Type,
			"product_id", input.event.ProductID,
			"source", input.source,
			"code", "OUTBOX_WRITE_FAILED",
			"error", input.cause,
		)
		return input.cause
	}
	bodyBytes := input.rawBody
	if len(bodyBytes) == 0 {
		encoded, err := json.Marshal(input.event)
		if err != nil {
			return fmt.Errorf("encode outbox body: %w", err)
		}
		bodyBytes = encoded
	}
	var productID *int
	if input.event.ProductID > 0 {
		pid := input.event.ProductID
		productID = &pid
	}
	record := FailedMessage{
		MessageID:  input.event.ID,
		EventType:  input.event.Type,
		ProductID:  productID,
		Exchange:   input.exchange,
		RoutingKey: input.routingKey,
		Headers:    encodeHeadersJSON(input.headers),
		Body:       string(bodyBytes),
		Source:     input.source,
		LastError:  input.cause.Error(),
	}
	if err := p.store.SaveFailedMessage(ctx, record); err != nil {
		p.metrics.Increment(observability.OutboxWriteFailures)
		p.logger.Error("outbox fallback write failed",
			"message_id", input.event.ID,
			"event_type", input.event.Type,
			"product_id", input.event.ProductID,
			"source", input.source,
			"code", "OUTBOX_WRITE_FAILED",
			"publish_error", input.cause,
			"outbox_error", err,
		)
		return fmt.Errorf("write failed message to outbox: %w", err)
	}
	p.metrics.Increment(observability.OutboxWritten)
	p.logger.Warn("outbox.written",
		"message_id", input.event.ID,
		"event_type", input.event.Type,
		"product_id", input.event.ProductID,
		"source", input.source,
		"routing_key", input.routingKey,
		"code", "OUTBOX_WRITTEN",
		"error", input.cause,
	)
	return nil
}
