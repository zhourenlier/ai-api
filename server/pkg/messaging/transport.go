package messaging

import (
	"context"
	"fmt"
	"sync"

	"github.com/rabbitmq/amqp091-go"
	"project.com/conf"
)

type rabbitTransport struct {
	connection *amqp091.Connection
	publisher  *amqp091.Channel
	queue      string
	mutex      sync.Mutex
	consumers  []*amqp091.Channel
}

func newRabbitTransport(config *conf.Configs) (*rabbitTransport, string, error) {
	if config.RabbitMQ.Source == "" {
		return nil, "", fmt.Errorf("rabbitmq.source is required")
	}
	connection, err := amqp091.Dial(config.RabbitMQ.Source)
	if err != nil {
		return nil, "", fmt.Errorf("connect rabbitmq: %w", err)
	}
	publisher, err := connection.Channel()
	if err != nil {
		_ = connection.Close()
		return nil, "", fmt.Errorf("open rabbitmq channel: %w", err)
	}
	if err = publisher.Confirm(false); err != nil {
		_ = publisher.Close()
		_ = connection.Close()
		return nil, "", fmt.Errorf("enable publisher confirms: %w", err)
	}
	prefix := config.RabbitMQ.Prefix
	transport := &rabbitTransport{connection: connection, publisher: publisher, queue: prefix + "worker"}
	retryQueue := prefix + "retry"
	if err = transport.declareTopology(retryQueue, prefix+"dead"); err != nil {
		_ = transport.Close()
		return nil, "", err
	}
	return transport, retryQueue, nil
}

func (transport *rabbitTransport) declareTopology(retryQueue, deadQueue string) error {
	deadExchange := eventsExchange + ".dlx"
	if err := transport.publisher.ExchangeDeclare(eventsExchange, "topic", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare events exchange: %w", err)
	}
	if err := transport.publisher.ExchangeDeclare(deadExchange, "topic", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare dead-letter exchange: %w", err)
	}
	if _, err := transport.publisher.QueueDeclare(transport.queue, true, false, false, false, amqp091.Table{"x-dead-letter-exchange": deadExchange}); err != nil {
		return fmt.Errorf("declare worker queue: %w", err)
	}
	if err := transport.publisher.QueueBind(transport.queue, "#", eventsExchange, false, nil); err != nil {
		return fmt.Errorf("bind worker queue: %w", err)
	}
	if _, err := transport.publisher.QueueDeclare(deadQueue, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare dead-letter queue: %w", err)
	}
	if err := transport.publisher.QueueBind(deadQueue, "#", deadExchange, false, nil); err != nil {
		return fmt.Errorf("bind dead-letter queue: %w", err)
	}
	if _, err := transport.publisher.QueueDeclare(retryQueue, true, false, false, false, amqp091.Table{"x-dead-letter-exchange": eventsExchange, "x-message-ttl": int32(30000)}); err != nil {
		return fmt.Errorf("declare retry queue: %w", err)
	}
	return nil
}

func (transport *rabbitTransport) PublishConfirmed(ctx context.Context, exchange, key string, message amqp091.Publishing) error {
	transport.mutex.Lock()
	defer transport.mutex.Unlock()
	confirmation, err := transport.publisher.PublishWithDeferredConfirmWithContext(ctx, exchange, key, false, false, message)
	if err != nil {
		return err
	}
	acknowledged, err := confirmation.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !acknowledged {
		return fmt.Errorf("broker rejected message %s", message.MessageId)
	}
	return nil
}

func (transport *rabbitTransport) Consume(ctx context.Context) (<-chan amqp091.Delivery, error) {
	channel, err := transport.connection.Channel()
	if err != nil {
		return nil, fmt.Errorf("open consumer channel: %w", err)
	}
	if err = channel.Qos(10, 0, false); err != nil {
		_ = channel.Close()
		return nil, fmt.Errorf("set consumer qos: %w", err)
	}
	deliveries, err := channel.ConsumeWithContext(ctx, transport.queue, "", false, false, false, false, nil)
	if err != nil {
		_ = channel.Close()
		return nil, fmt.Errorf("consume events: %w", err)
	}
	transport.mutex.Lock()
	transport.consumers = append(transport.consumers, channel)
	transport.mutex.Unlock()
	return deliveries, nil
}

func (transport *rabbitTransport) Close() error {
	transport.mutex.Lock()
	defer transport.mutex.Unlock()
	for _, channel := range transport.consumers {
		_ = channel.Close()
	}
	if transport.publisher != nil {
		_ = transport.publisher.Close()
	}
	if transport.connection != nil {
		return transport.connection.Close()
	}
	return nil
}
