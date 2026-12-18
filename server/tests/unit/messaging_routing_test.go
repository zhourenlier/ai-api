package unit

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"project.com/conf"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
)

func TestRoutingAndEventValidation(t *testing.T) {
	key, err := messaging.BuildRoutingKey(messaging.EventProductUserRegistered, messaging.QueueModeShared, "app_a")
	if err != nil || key != "product.shared.app_a.user.registered" {
		t.Fatalf("unexpected shared routing key: %q err=%v", key, err)
	}
	key, err = messaging.BuildRoutingKey(messaging.EventProductUserRegistered, messaging.QueueModeDedicated, "app_a")
	if err != nil || key != "product.dedicated.app_a.user.registered" {
		t.Fatalf("unexpected dedicated routing key: %q err=%v", key, err)
	}
	badProductEvent := messaging.Event{ID: "1", Type: messaging.EventProductUserRegistered, Version: 1, OccurredAt: time.Now()}
	if err := badProductEvent.Validate(); err == nil {
		t.Fatal("expected product event without productId to fail validation")
	}
	badPlatformEvent := messaging.Event{ID: "2", Type: messaging.EventProductProvisionRequested, Version: 1, OccurredAt: time.Now(), ProductID: 1}
	if err := badPlatformEvent.Validate(); err == nil {
		t.Fatal("expected platform event with productId to fail validation")
	}
}

type stubFailTransport struct{ err error }

func (s *stubFailTransport) PublishConfirmed(context.Context, string, string, amqp091.Publishing) error {
	return s.err
}
func (s *stubFailTransport) Consume(context.Context) (<-chan amqp091.Delivery, error) {
	return nil, nil
}
func (s *stubFailTransport) Close() error { return nil }

type stubOutboxStore struct {
	saved []messaging.FailedMessage
	err   error
}

func (s *stubOutboxStore) SaveFailedMessage(_ context.Context, msg messaging.FailedMessage) error {
	if s.err != nil {
		return s.err
	}
	s.saved = append(s.saved, msg)
	return nil
}

func TestPublisherFallbackToOutbox(t *testing.T) {
	metrics := observability.NewMetrics()
	store := &stubOutboxStore{}
	client := messaging.NewClient(&stubFailTransport{err: errors.New("broker down")}, "project.product.worker.retry", nil, metrics)
	pub := messaging.NewPublisher(client, store, nil, metrics)

	event := messaging.Event{
		ID:         "msg-1",
		Type:       messaging.EventProductUserRegistered,
		Version:    1,
		OccurredAt: time.Now(),
		ProductID:  7,
		Payload:    json.RawMessage(`{"userId":9}`),
	}
	if err := pub.Publish(context.Background(), event, messaging.QueueModeShared, "app_a"); err != nil {
		t.Fatalf("expected fallback to outbox without error, got %v", err)
	}
	if len(store.saved) != 1 || store.saved[0].ProductID == nil || *store.saved[0].ProductID != 7 || store.saved[0].RoutingKey != "product.shared.app_a.user.registered" {
		t.Fatalf("unexpected saved outbox message: %+v", store.saved)
	}
	store.err = errors.New("master db down")
	if err := pub.Publish(context.Background(), event, messaging.QueueModeShared, "app_a"); err == nil {
		t.Fatal("expected error when both rabbitmq and outbox fail")
	}
	if metrics.Snapshot()[string(observability.OutboxWriteFailures)] == 0 {
		t.Fatal("expected OutboxWriteFailures metric increment")
	}

	nilClientStore := &stubOutboxStore{}
	nilClientPub := messaging.NewPublisher(nil, nilClientStore, nil, metrics).SetPrefix("acme")
	if err := nilClientPub.Publish(context.Background(), event, messaging.QueueModeShared, "app_a"); err != nil {
		t.Fatalf("expected nil-client fallback to outbox without error, got %v", err)
	}
	if len(nilClientStore.saved) != 1 || nilClientStore.saved[0].Exchange != "acme.events" {
		t.Fatalf("expected custom exchange acme.events, got %+v", nilClientStore.saved)
	}
}

type stubCaptureTransport struct {
	exchange   string
	routingKey string
	msg        amqp091.Publishing
}

func (s *stubCaptureTransport) PublishConfirmed(_ context.Context, exchange, routingKey string, msg amqp091.Publishing) error {
	s.exchange = exchange
	s.routingKey = routingKey
	s.msg = msg
	return nil
}
func (s *stubCaptureTransport) Consume(context.Context) (<-chan amqp091.Delivery, error) {
	return nil, nil
}
func (s *stubCaptureTransport) Close() error { return nil }

func TestDelayedExchangeTopologyAndPublishDelayed(t *testing.T) {
	topo := messaging.BuildTopology(conf.RabbitMQ{Prefix: "acme", DelayedExchangeEnabled: true})
	if topo.DelayedExchange != "acme.events.delayed" || !topo.DelayedExchangeEnabled {
		t.Fatalf("unexpected delayed topology: %+v", topo)
	}

	capture := &stubCaptureTransport{}
	metrics := observability.NewMetrics()
	client := messaging.NewClientWithTopology(capture, topo, nil, metrics)
	pub := messaging.NewPublisher(client, &stubOutboxStore{}, nil, metrics).SetPrefix("acme")

	evt := messaging.Event{
		ID:         "msg-delay-1",
		Type:       messaging.EventProductSourceEventReported,
		Version:    1,
		OccurredAt: time.Now(),
		ProductID:  7,
		Payload:    json.RawMessage(`{"source":"default","eventType":6,"deviceCode":"dev-1"}`),
	}
	if err := pub.PublishDelayed(context.Background(), evt, messaging.QueueModeShared, "app_a", 60*time.Second); err != nil {
		t.Fatalf("PublishDelayed failed: %v", err)
	}
	if capture.exchange != "acme.events.delayed" || capture.routingKey != "product.shared.app_a.source.event_reported" {
		t.Fatalf("unexpected target exchange/key: %s / %s", capture.exchange, capture.routingKey)
	}
	if delayVal, ok := capture.msg.Headers[messaging.HeaderDelay].(int64); !ok || delayVal != 60000 {
		t.Fatalf("expected int64 x-delay=60000, got %#v", capture.msg.Headers[messaging.HeaderDelay])
	}

	// delay <= 0 自动退化为实时交换机，不写 x-delay
	if err := pub.PublishDelayed(context.Background(), evt, messaging.QueueModeShared, "app_a", 0); err != nil {
		t.Fatalf("PublishDelayed(0) failed: %v", err)
	}
	if capture.exchange != "acme.events" {
		t.Fatalf("expected realtime exchange for delay=0, got %s", capture.exchange)
	}
	if _, hasDelay := capture.msg.Headers[messaging.HeaderDelay]; hasDelay {
		t.Fatal("realtime publish should not include x-delay header")
	}

	// 超过 24h 上限应报错
	if err := pub.PublishDelayed(context.Background(), evt, messaging.QueueModeShared, "app_a", 25*time.Hour); err == nil {
		t.Fatal("expected error when delay exceeds MaxDelayDuration")
	}

	// 延迟发布失败兜底写 Outbox 后，经 PublishRawConfirmed 补发时 x-delay 必须还原为 int64（而非 float64）
	outboxStore := &stubOutboxStore{}
	failClient := messaging.NewClientWithTopology(&stubFailTransport{err: errors.New("broker down")}, topo, nil, metrics)
	failPub := messaging.NewPublisher(failClient, outboxStore, nil, metrics).SetPrefix("acme")
	if err := failPub.PublishDelayed(context.Background(), evt, messaging.QueueModeShared, "app_a", 60*time.Second); err != nil {
		t.Fatalf("expected delayed outbox fallback, got %v", err)
	}
	if len(outboxStore.saved) != 1 || outboxStore.saved[0].Exchange != "acme.events.delayed" {
		t.Fatalf("unexpected delayed outbox record: %+v", outboxStore.saved)
	}
	saved := outboxStore.saved[0]
	if err := client.PublishRawConfirmed(context.Background(), messaging.RawMessage{
		Exchange:    saved.Exchange,
		RoutingKey:  saved.RoutingKey,
		MessageID:   saved.MessageID,
		EventType:   saved.EventType,
		HeadersJSON: saved.Headers,
		Body:        saved.Body,
	}); err != nil {
		t.Fatalf("PublishRawConfirmed failed: %v", err)
	}
	if replayDelay, ok := capture.msg.Headers[messaging.HeaderDelay].(int64); !ok || replayDelay != 60000 {
		t.Fatalf("expected replayed x-delay to be int64(60000), got %T %#v", capture.msg.Headers[messaging.HeaderDelay], capture.msg.Headers[messaging.HeaderDelay])
	}

	// 消费重试必须清除残留 x-delay 头，避免二次延迟
	delivery := amqp091.Delivery{
		Body:    []byte(`{}`),
		Headers: amqp091.Table{messaging.HeaderDelay: int64(60000)},
	}
	if err := client.RetryToQueue(context.Background(), topo.Product.RetryQueue, evt, delivery); err != nil {
		t.Fatalf("RetryToQueue failed: %v", err)
	}
	if _, hasDelay := capture.msg.Headers[messaging.HeaderDelay]; hasDelay {
		t.Fatal("expected RetryToQueue to strip x-delay header")
	}

	// 验证按事件名/枚举查询配置延迟
	analyticsCfg := conf.Analytics{EventDelays: map[string]time.Duration{"online": 60 * time.Second}}
	if got := analyticsCfg.EventDelayByKey("online", messaging.SourceEventOnline); got != 60*time.Second {
		t.Fatalf("expected 60s for online, got %v", got)
	}
	if got := analyticsCfg.EventDelayByKey("buy", messaging.SourceEventBuy); got != 0 {
		t.Fatalf("expected 0 for buy, got %v", got)
	}
}
