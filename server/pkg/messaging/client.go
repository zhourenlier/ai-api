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

type Transport interface {
	PublishConfirmed(context.Context, string, string, amqp091.Publishing) error
	Consume(context.Context) (<-chan amqp091.Delivery, error)
	Close() error
}

type Client struct {
	transport  Transport
	retryQueue string
	logger     *slog.Logger
	metrics    *observability.Metrics
}

// New creates a RabbitMQ transport with publisher confirms enabled.
func New(config *conf.Configs, logger *slog.Logger, metrics *observability.Metrics) (*Client, func(), error) {
	transport, retryQueue, err := newRabbitTransport(config)
	if err != nil {
		return nil, nil, err
	}
	client := NewClient(transport, retryQueue, logger, metrics)
	return client, func() { _ = client.Close() }, nil
}

// NewClient creates a client over a replaceable transport for tests and broker adapters.
func NewClient(transport Transport, retryQueue string, logger *slog.Logger, metrics *observability.Metrics) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	if metrics == nil {
		metrics = observability.NewMetrics()
	}
	return &Client{transport: transport, retryQueue: retryQueue, logger: logger, metrics: metrics}
}

// Publish validates and publishes an event, waiting for broker confirmation.
func (client *Client) Publish(ctx context.Context, event Event) error {
	if err := event.Validate(); err != nil {
		return err
	}
	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode event: %w", err)
	}
	started := time.Now()
	err = client.transport.PublishConfirmed(ctx, eventsExchange, event.Type, publishing(event, body, nil))
	if err != nil {
		client.metrics.Increment(observability.MessagePublishFailures)
		client.logger.Error("event publish failed", "message_id", event.ID, "event_type", event.Type, "correlation_id", event.CorrelationID, "result", "failure", "code", "PUBLISH_CONFIRM_FAILED", "duration_ms", time.Since(started).Milliseconds(), "error", err)
		return fmt.Errorf("publish event: %w", err)
	}
	client.metrics.Increment(observability.MessagesPublished)
	return nil
}

// Retry republishes an event to the delayed retry queue and waits for confirmation.
func (client *Client) Retry(ctx context.Context, event Event, delivery amqp091.Delivery) error {
	headers := cloneHeaders(delivery.Headers)
	count := retryCount(headers)
	headers["x-retry-count"] = int32(count + 1)
	started := time.Now()
	err := client.transport.PublishConfirmed(ctx, "", client.retryQueue, publishing(event, delivery.Body, headers))
	if err != nil {
		client.metrics.Increment(observability.MessageRetryFailures)
		client.logger.Error("event retry publish failed", "message_id", event.ID, "event_type", event.Type, "correlation_id", event.CorrelationID, "retry_count", count+1, "result", "failure", "code", "RETRY_CONFIRM_FAILED", "duration_ms", time.Since(started).Milliseconds(), "error", err)
		return fmt.Errorf("publish retry: %w", err)
	}
	client.metrics.Increment(observability.MessagesRetried)
	return nil
}

func (client *Client) Consume(ctx context.Context) (<-chan amqp091.Delivery, error) {
	return client.transport.Consume(ctx)
}

func (client *Client) Close() error { return client.transport.Close() }

func publishing(event Event, body []byte, headers amqp091.Table) amqp091.Publishing {
	return amqp091.Publishing{ContentType: "application/json", DeliveryMode: amqp091.Persistent, MessageId: event.ID, Type: event.Type, CorrelationId: event.CorrelationID, Timestamp: event.OccurredAt, Body: body, Headers: headers}
}
