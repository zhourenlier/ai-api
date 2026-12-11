package unit

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/rabbitmq/amqp091-go"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/services/worker/consumer"
)

type workerHarness struct {
	trace                                                      []string
	deliveries                                                 []amqp091.Delivery
	duplicate, concurrent                                      bool
	checkErr, markErr, handlerErr, publishErr, ackErr, nackErr error
}

func (h *workerHarness) IsProcessed(context.Context, string, string) (bool, error) {
	h.trace = append(h.trace, "check")
	return h.duplicate, h.checkErr
}
func (h *workerHarness) MarkProcessed(context.Context, string, string) (bool, error) {
	h.trace = append(h.trace, "mark")
	return !h.concurrent, h.markErr
}
func (h *workerHarness) EventType() string { return "admin.changed" }
func (h *workerHarness) Handle(context.Context, messaging.Event) error {
	h.trace = append(h.trace, "handle")
	return h.handlerErr
}
func (h *workerHarness) PublishConfirmed(context.Context, string, string, amqp091.Publishing) error {
	h.trace = append(h.trace, "confirm")
	return h.publishErr
}
func (h *workerHarness) Consume(context.Context) (<-chan amqp091.Delivery, error) {
	ch := make(chan amqp091.Delivery, len(h.deliveries))
	for _, d := range h.deliveries {
		ch <- d
	}
	close(ch)
	return ch, nil
}
func (h *workerHarness) Close() error           { return nil }
func (h *workerHarness) Ack(uint64, bool) error { h.trace = append(h.trace, "ack"); return h.ackErr }
func (h *workerHarness) Nack(_ uint64, _ bool, requeue bool) error {
	if requeue {
		h.trace = append(h.trace, "requeue")
	} else {
		h.trace = append(h.trace, "dlq")
	}
	return h.nackErr
}
func (h *workerHarness) Reject(uint64, bool) error { return errors.New("unexpected reject") }

func TestWorkerDeliveryMatrix(t *testing.T) {
	failure := errors.New("failure")
	for _, tc := range []struct {
		name                       string
		configure                  func(*workerHarness)
		invalid, unknown, canceled bool
		attempts                   any
		want                       []string
		err                        string
		metric                     observability.Counter
	}{
		{name: "success", want: []string{"check", "handle", "mark", "ack"}, metric: observability.MessagesProcessed},
		{name: "duplicate", configure: func(h *workerHarness) { h.duplicate = true }, want: []string{"check", "ack"}, metric: observability.MessagesDuplicate},
		{name: "concurrent", configure: func(h *workerHarness) { h.concurrent = true }, want: []string{"check", "handle", "mark", "ack"}, metric: observability.MessagesDuplicate},
		{name: "invalid", invalid: true, want: []string{"dlq"}, metric: observability.MessagesDeadLettered},
		{name: "unknown", unknown: true, want: []string{"check", "dlq"}, metric: observability.MessagesDeadLettered},
		{name: "check failure", configure: func(h *workerHarness) { h.checkErr = failure }, want: []string{"check", "confirm", "ack"}, metric: observability.MessagesRetried},
		{name: "handler failure", configure: func(h *workerHarness) { h.handlerErr = failure }, want: []string{"check", "handle", "confirm", "ack"}, metric: observability.MessagesRetried},
		{name: "mark failure", configure: func(h *workerHarness) { h.markErr = failure }, want: []string{"check", "handle", "mark", "confirm", "ack"}, metric: observability.MessagesRetried},
		{name: "permanent", configure: func(h *workerHarness) { h.handlerErr = consumer.Permanent(failure) }, want: []string{"check", "handle", "dlq"}, metric: observability.MessagesDeadLettered},
		{name: "limit int32", attempts: int32(3), configure: func(h *workerHarness) { h.handlerErr = failure }, want: []string{"check", "handle", "dlq"}, metric: observability.MessagesDeadLettered},
		{name: "limit int64", attempts: int64(3), configure: func(h *workerHarness) { h.handlerErr = failure }, want: []string{"check", "handle", "dlq"}, metric: observability.MessagesDeadLettered},
		{name: "limit int", attempts: 3, configure: func(h *workerHarness) { h.handlerErr = failure }, want: []string{"check", "handle", "dlq"}, metric: observability.MessagesDeadLettered},
		{name: "retry rejected", configure: func(h *workerHarness) { h.handlerErr = failure; h.publishErr = failure }, want: []string{"check", "handle", "confirm", "dlq"}, metric: observability.MessageRetryFailures},
		{name: "shutdown failure", canceled: true, configure: func(h *workerHarness) { h.handlerErr = failure }, want: []string{"check", "handle", "requeue"}},
		{name: "shutdown success still ACK", canceled: true, want: []string{"check", "handle", "mark", "ack"}},
		{name: "ack failure", configure: func(h *workerHarness) { h.ackErr = failure }, want: []string{"check", "handle", "mark", "ack"}, err: "ack message"},
		{name: "retry ack failure", configure: func(h *workerHarness) { h.handlerErr = failure; h.ackErr = failure }, want: []string{"check", "handle", "confirm", "ack"}, err: "ack retried message"},
		{name: "nack failure", invalid: true, configure: func(h *workerHarness) { h.nackErr = failure }, want: []string{"dlq"}, err: "dead-letter failed message"},
		{name: "retry fallback failure", configure: func(h *workerHarness) { h.handlerErr = failure; h.publishErr = failure; h.nackErr = failure }, want: []string{"check", "handle", "confirm", "dlq"}, err: "dead-letter fallback"},
		{name: "shutdown nack failure", canceled: true, configure: func(h *workerHarness) { h.handlerErr = failure; h.nackErr = failure }, want: []string{"check", "handle", "requeue"}, err: "requeue message during shutdown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := &workerHarness{}
			if tc.configure != nil {
				tc.configure(h)
			}
			event := validEvent()
			if tc.unknown {
				event.Type = "unknown"
			}
			body, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			if tc.invalid {
				body = []byte("invalid")
			}
			h.deliveries = []amqp091.Delivery{{Body: body, Headers: amqp091.Table{"x-retry-count": tc.attempts}, Acknowledger: h, DeliveryTag: 1}}
			metrics := observability.NewMetrics()
			logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
			client := messaging.NewClient(h, "retry", logger, metrics)
			registry, err := consumer.NewRegistry(h)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			err = consumer.NewConsumer(h, client, registry, logger, metrics, 3).Run(ctx)
			if tc.err == "" && err != nil || tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
				t.Fatalf("error=%v want=%q", err, tc.err)
			}
			if !reflect.DeepEqual(h.trace, tc.want) {
				t.Fatalf("trace=%v want=%v", h.trace, tc.want)
			}
			if tc.metric != "" && metrics.Snapshot()[string(tc.metric)] != 1 {
				t.Fatalf("metrics=%v", metrics.Snapshot())
			}
		})
	}
}
