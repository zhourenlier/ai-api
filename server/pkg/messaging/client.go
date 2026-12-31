package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"project.com/conf"
	"project.com/pkg/observability"
)

const (
	// HeaderDelay 是 rabbitmq_delayed_message_exchange 插件约定的延迟毫秒数 AMQP Header 键名。
	HeaderDelay = "x-delay"
	// MaxDelayDuration 限制单条延迟消息允许的最大延迟时长，避免误传超长延迟撑爆节点磁盘表。
	MaxDelayDuration = 24 * time.Hour
)

// Client 封装基于 RabbitMQ 的确认发布、通用延迟发布、延时重试与按队列消费基础能力。
type Client struct {
	transport       Transport
	exchange        string
	delayedExchange string
	delayedEnabled  bool
	retryQueue      string
	topology        TopologyConfig
	logger          *slog.Logger
	metrics         *observability.Metrics
}

// New 创建带双队列拓扑与 publisher confirm 的 RabbitMQ 客户端及资源清理函数。
func New(config *conf.Configs, logger *slog.Logger, metrics *observability.Metrics) (*Client, func(), error) {
	transport, topology, err := newRabbitTransport(config)
	if err != nil {
		return nil, nil, err
	}
	client := NewClientWithTopology(transport, topology, logger, metrics)
	return client, func() { _ = client.Close() }, nil
}

// NewClient 基于可替换 Transport 创建客户端，供单元测试与轻量适配器使用。
func NewClient(transport Transport, retryQueue string, logger *slog.Logger, metrics *observability.Metrics) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	if metrics == nil {
		metrics = observability.NewMetrics()
	}
	return &Client{
		transport:       transport,
		exchange:        ExchangeName("project"),
		delayedExchange: DelayedExchangeName("project"),
		retryQueue:      retryQueue,
		logger:          logger,
		metrics:         metrics,
	}
}

// NewClientWithTopology 基于完整双队列拓扑规格创建客户端。
func NewClientWithTopology(transport Transport, topology TopologyConfig, logger *slog.Logger, metrics *observability.Metrics) *Client {
	client := NewClient(transport, topology.Product.RetryQueue, logger, metrics)
	client.exchange = topology.Exchange
	if topology.DelayedExchange != "" {
		client.delayedExchange = topology.DelayedExchange
	}
	client.delayedEnabled = topology.DelayedExchangeEnabled
	client.topology = topology
	return client
}

// Topology 返回当前客户端声明的双队列拓扑规格。
func (client *Client) Topology() TopologyConfig {
	return client.topology
}

// Publish 校验事件并以事件类型为默认路由键直连发布，等待 broker 确认。
func (client *Client) Publish(ctx context.Context, event Event) error {
	return client.PublishWithRoutingKey(ctx, event, event.Type)
}

// PublishWithRoutingKey 校验事件并按指定路由键发布到 topic 交换机，等待 broker 确认。
func (client *Client) PublishWithRoutingKey(ctx context.Context, event Event, routingKey string) error {
	return client.publishToExchange(ctx, client.exchange, routingKey, event, nil)
}

// PublishDelayedWithRoutingKey 按指定延迟时长将事件发布到 x-delayed-message 延迟交换机（写入 int64 毫秒头 x-delay）。
func (client *Client) PublishDelayedWithRoutingKey(ctx context.Context, event Event, routingKey string, delay time.Duration) error {
	if delay <= 0 {
		return client.PublishWithRoutingKey(ctx, event, routingKey)
	}
	if !client.delayedEnabled {
		return fmt.Errorf("delayed exchange is disabled in rabbitmq configuration")
	}
	if delay > MaxDelayDuration {
		return fmt.Errorf("delay duration %s exceeds max limit %s", delay, MaxDelayDuration)
	}
	extra := amqp091.Table{HeaderDelay: int64(delay.Milliseconds())}
	return client.publishToExchange(ctx, client.delayedExchange, routingKey, event, extra)
}

// publishToExchange 校验并序列化事件后投递到目标交换机并等待 broker 确认，供实时与延迟发布复用。
func (client *Client) publishToExchange(ctx context.Context, exchange, routingKey string, event Event, extraHeaders amqp091.Table) error {
	if err := event.Validate(); err != nil {
		return err
	}
	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode event: %w", err)
	}
	headers := mergeEventHeaders(event, extraHeaders)
	if tp := observability.TraceparentFromContext(ctx); tp != "" {
		headers[observability.TraceparentHeader] = tp
	}
	started := time.Now()
	err = client.transport.PublishConfirmed(ctx, exchange, routingKey, publishing(event, body, headers))
	if err != nil {
		client.metrics.Increment(observability.MessagePublishFailures)
		client.logger.Error("event publish failed",
			"message_id", event.ID,
			"event_type", event.Type,
			"product_id", event.ProductID,
			"exchange", exchange,
			"routing_key", routingKey,
			"correlation_id", event.CorrelationID,
			"result", "failure",
			"code", "PUBLISH_CONFIRM_FAILED",
			"duration_ms", time.Since(started).Milliseconds(),
			"error", err,
		)
		return fmt.Errorf("publish event: %w", err)
	}
	client.metrics.Increment(observability.MessagesPublished)
	return nil
}

// RawMessage 描述需要原样补发到指定交换机与路由键的原始消息参数。
type RawMessage struct {
	Exchange    string
	RoutingKey  string
	MessageID   string
	EventType   string
	HeadersJSON string
	Body        string
}

// PublishRawConfirmed 原样发布消息到指定交换机与路由键并等待确认，专供 Outbox Relay 补发使用。
func (client *Client) PublishRawConfirmed(ctx context.Context, raw RawMessage) error {
	headers := decodeHeadersJSON(raw.HeadersJSON)
	msg := amqp091.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp091.Persistent,
		MessageId:    raw.MessageID,
		Type:         raw.EventType,
		Timestamp:    time.Now(),
		Body:         []byte(raw.Body),
		Headers:      headers,
	}
	return client.transport.PublishConfirmed(ctx, raw.Exchange, raw.RoutingKey, msg)
}

// Retry 将消息投入默认延时重试队列并等待 broker 确认。
func (client *Client) Retry(ctx context.Context, event Event, delivery amqp091.Delivery) error {
	return client.RetryToQueue(ctx, client.retryQueue, event, delivery)
}

// RetryToQueue 将消息通过默认交换机直达指定工作队列的专属重试队列，清除残留 x-delay、递增 x-retry-count 并等待确认。
func (client *Client) RetryToQueue(ctx context.Context, retryQueue string, event Event, delivery amqp091.Delivery) error {
	headers := cloneHeaders(delivery.Headers)
	delete(headers, HeaderDelay)
	count := retryCount(headers)
	headers["x-retry-count"] = int32(count + 1)
	if event.ProductID > 0 {
		headers["x-product-id"] = int64(event.ProductID)
	}
	started := time.Now()
	err := client.transport.PublishConfirmed(ctx, "", retryQueue, publishing(event, delivery.Body, headers))
	if err != nil {
		client.metrics.Increment(observability.MessageRetryFailures)
		client.logger.Error("event retry publish failed",
			"message_id", event.ID,
			"event_type", event.Type,
			"product_id", event.ProductID,
			"retry_queue", retryQueue,
			"correlation_id", event.CorrelationID,
			"retry_count", count+1,
			"result", "failure",
			"code", "RETRY_CONFIRM_FAILED",
			"duration_ms", time.Since(started).Milliseconds(),
			"error", err,
		)
		return fmt.Errorf("publish retry: %w", err)
	}
	client.metrics.Increment(observability.MessagesRetried)
	return nil
}

// RetryDelayed 在开启延迟交换机时按指定退避时长通过 x-delayed-message 重投失败消息并递增重试次数。
func (client *Client) RetryDelayed(ctx context.Context, event Event, delivery amqp091.Delivery, delay time.Duration) error {
	if !client.delayedEnabled {
		return fmt.Errorf("delayed exchange is disabled in rabbitmq configuration")
	}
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
	headers := cloneHeaders(delivery.Headers)
	count := retryCount(headers)
	headers["x-retry-count"] = int32(count + 1)
	headers[HeaderDelay] = int64(delay.Milliseconds())
	if event.ProductID > 0 {
		headers["x-product-id"] = int64(event.ProductID)
	}
	started := time.Now()
	err := client.transport.PublishConfirmed(ctx, client.delayedExchange, routingKey, publishing(event, delivery.Body, headers))
	if err != nil {
		client.metrics.Increment(observability.MessageRetryFailures)
		client.logger.Error("event delayed retry publish failed",
			"message_id", event.ID,
			"event_type", event.Type,
			"product_id", event.ProductID,
			"routing_key", routingKey,
			"delay_ms", delay.Milliseconds(),
			"correlation_id", event.CorrelationID,
			"retry_count", count+1,
			"result", "failure",
			"code", "RETRY_CONFIRM_FAILED",
			"duration_ms", time.Since(started).Milliseconds(),
			"error", err,
		)
		return fmt.Errorf("publish delayed retry: %w", err)
	}
	client.metrics.Increment(observability.MessagesRetried)
	return nil
}

// Consume 开启默认工作队列消费流。
func (client *Client) Consume(ctx context.Context) (<-chan amqp091.Delivery, error) {
	return client.transport.Consume(ctx)
}

// ConsumeQueue 按指定队列名称与 QoS 开启独立消费流。
func (client *Client) ConsumeQueue(ctx context.Context, queueName string, qos int) (<-chan amqp091.Delivery, error) {
	if extended, ok := client.transport.(QueueConsumerTransport); ok {
		return extended.ConsumeQueue(ctx, queueName, qos)
	}
	return client.transport.Consume(ctx)
}

// Close 关闭底层 RabbitMQ 传输连接。
func (client *Client) Close() error { return client.transport.Close() }

// eventHeaders 为事件附加追踪 Header（产品消息携带整数 x-product-id 便于排查）。
func eventHeaders(event Event) amqp091.Table {
	if event.ProductID <= 0 {
		return nil
	}
	return amqp091.Table{"x-product-id": int64(event.ProductID)}
}

// mergeEventHeaders 合并基础事件追踪 Header 与扩展 Header（如 x-delay），避免共享底层 map。
func mergeEventHeaders(event Event, extra amqp091.Table) amqp091.Table {
	base := eventHeaders(event)
	if len(extra) == 0 {
		return base
	}
	merged := make(amqp091.Table, len(base)+len(extra))
	for k, v := range base {
		merged[k] = v
	}
	for k, v := range extra {
		merged[k] = v
	}
	return merged
}

// publishing 构造持久化 JSON 格式的 AMQP 发布对象。
func publishing(event Event, body []byte, headers amqp091.Table) amqp091.Publishing {
	return amqp091.Publishing{
		ContentType:   "application/json",
		DeliveryMode:  amqp091.Persistent,
		MessageId:     event.ID,
		Type:          event.Type,
		CorrelationId: event.CorrelationID,
		Timestamp:     event.OccurredAt,
		Body:          body,
		Headers:       headers,
	}
}
