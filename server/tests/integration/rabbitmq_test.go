//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"project.com/conf"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
)

// TestRabbitMQConfirmedPublishAndDeadLetter validates broker confirms, event
// metadata preservation, manual rejection, and the durable dead-letter binding.
func TestRabbitMQConfirmedPublishAndDeadLetter(t *testing.T) {
	requireIntegration(t)
	prefix := fmt.Sprintf("integration.%d.", time.Now().UnixNano())
	config := &conf.Configs{RabbitMQ: conf.RabbitMQ{Source: os.Getenv("RABBITMQ_URL"), Prefix: prefix}}
	metrics := observability.NewMetrics()
	client, cleanup, err := messaging.New(config, slog.New(slog.NewTextHandler(io.Discard, nil)), metrics)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	connection, err := amqp091.Dial(os.Getenv("RABBITMQ_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	channel, err := connection.Channel()
	if err != nil {
		t.Fatal(err)
	}
	defer channel.Close()
	defer deleteQueue(t, channel, prefix+"worker")
	defer deleteQueue(t, channel, prefix+"retry")
	defer deleteQueue(t, channel, prefix+"dead")

	event := messaging.Event{ID: "integration-message-" + prefix, Type: "integration.unknown", Version: 1, OccurredAt: time.Now().UTC(), CorrelationID: "integration-correlation", Payload: json.RawMessage(`{"source":"integration"}`)}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = client.Publish(ctx, event); err != nil {
		t.Fatal(err)
	}
	delivery, ok, err := channel.Get(prefix+"worker", false)
	if err != nil || !ok {
		t.Fatalf("get worker delivery: ok=%v err=%v", ok, err)
	}
	if delivery.MessageId != event.ID || delivery.Type != event.Type || delivery.CorrelationId != event.CorrelationID {
		t.Fatalf("event metadata changed: %#v", delivery)
	}
	if err = delivery.Reject(false); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		dead, found, getErr := channel.Get(prefix+"dead", true)
		if getErr != nil {
			t.Fatal(getErr)
		}
		if found {
			if dead.MessageId != event.ID {
				t.Fatalf("dead-letter message id=%q want=%q", dead.MessageId, event.ID)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("dead-letter message was not routed to the dead queue")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if metrics.Snapshot()[string(observability.MessagesPublished)] != 1 {
		t.Fatalf("metrics=%#v", metrics.Snapshot())
	}
}

func deleteQueue(t *testing.T, channel *amqp091.Channel, name string) {
	t.Helper()
	if _, err := channel.QueueDelete(name, false, false, false); err != nil {
		t.Logf("delete queue %s: %v", name, err)
	}
}
