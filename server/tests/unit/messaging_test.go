package unit

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
)

type publishedMessage struct {
	exchange, key string
	message       amqp091.Publishing
}

type fakeTransport struct {
	err      error
	messages []publishedMessage
}

func (transport *fakeTransport) PublishConfirmed(_ context.Context, exchange, key string, message amqp091.Publishing) error {
	transport.messages = append(transport.messages, publishedMessage{exchange: exchange, key: key, message: message})
	return transport.err
}
func (*fakeTransport) Consume(context.Context) (<-chan amqp091.Delivery, error) {
	channel := make(chan amqp091.Delivery)
	close(channel)
	return channel, nil
}
func (*fakeTransport) Close() error { return nil }

func TestMessagingPublishRecordsConfirmFailure(t *testing.T) {
	transport := &fakeTransport{err: errors.New("nack")}
	metrics := observability.NewMetrics()
	client := messaging.NewClient(transport, "retry", slog.New(slog.NewTextHandler(io.Discard, nil)), metrics)
	event := validEvent()
	if err := client.Publish(context.Background(), event); err == nil {
		t.Fatal("expected publish error")
	}
	if metrics.Snapshot()[string(observability.MessagePublishFailures)] != 1 {
		t.Fatalf("metrics = %#v", metrics.Snapshot())
	}
}

func TestMessagingRetryPreservesIdentityAndIncrementsHeader(t *testing.T) {
	transport := &fakeTransport{}
	metrics := observability.NewMetrics()
	client := messaging.NewClient(transport, "retry", slog.New(slog.NewTextHandler(io.Discard, nil)), metrics)
	event := validEvent()
	delivery := amqp091.Delivery{Body: []byte(`{"id":"event-1"}`), Headers: amqp091.Table{"x-retry-count": int32(1)}}
	if err := client.Retry(context.Background(), event, delivery); err != nil {
		t.Fatal(err)
	}
	message := transport.messages[0]
	if message.key != "retry" || message.message.MessageId != event.ID || message.message.Type != event.Type || message.message.CorrelationId != event.CorrelationID {
		t.Fatalf("metadata not preserved: %#v", message)
	}
	if message.message.Headers["x-retry-count"] != int32(2) || delivery.Headers["x-retry-count"] != int32(1) {
		t.Fatalf("headers mutated incorrectly: retry=%v original=%v", message.message.Headers, delivery.Headers)
	}
}

func validEvent() messaging.Event {
	return messaging.Event{ID: "event-1", Type: "admin.changed", Version: 1, OccurredAt: time.Now(), CorrelationID: "request-1", Payload: []byte(`{}`)}
}
