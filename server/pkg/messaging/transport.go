package messaging

import (
	"context"
	"fmt"
	"sync"

	"github.com/rabbitmq/amqp091-go"
	"project.com/conf"
)

// Transport 抽象 RabbitMQ 底层发布确认与队列消费通道，便于单元测试注入假实现。
type Transport interface {
	PublishConfirmed(context.Context, string, string, amqp091.Publishing) error
	Consume(context.Context) (<-chan amqp091.Delivery, error)
	Close() error
}

// QueueConsumerTransport 扩展支持按指定工作队列名称与 QoS 打开独立消费通道。
type QueueConsumerTransport interface {
	Transport
	ConsumeQueue(ctx context.Context, queueName string, qos int) (<-chan amqp091.Delivery, error)
}

const defaultPublishPoolSize = 8

type rabbitTransport struct {
	connection *amqp091.Connection
	pubPool    chan *amqp091.Channel
	topology   TopologyConfig
	mutex      sync.Mutex
	closed     bool
	consumers  []*amqp091.Channel
}

// newRabbitTransport 建立 RabbitMQ 连接、初始化有界 Confirm 发布通道池并幂等声明双队列拓扑。
func newRabbitTransport(config *conf.Configs) (*rabbitTransport, TopologyConfig, error) {
	if config.RabbitMQ.Source == "" {
		return nil, TopologyConfig{}, fmt.Errorf("rabbitmq.source is required")
	}
	connection, err := amqp091.Dial(config.RabbitMQ.Source)
	if err != nil {
		return nil, TopologyConfig{}, fmt.Errorf("connect rabbitmq: %w", err)
	}
	topology := BuildTopology(config.RabbitMQ)
	pool := make(chan *amqp091.Channel, defaultPublishPoolSize)
	transport := &rabbitTransport{
		connection: connection,
		pubPool:    pool,
		topology:   topology,
	}
	for i := 0; i < defaultPublishPoolSize; i++ {
		ch, openErr := openConfirmChannel(connection)
		if openErr != nil {
			_ = transport.Close()
			return nil, TopologyConfig{}, openErr
		}
		if i == 0 {
			if declErr := declareTopology(ch, topology); declErr != nil {
				_ = ch.Close()
				_ = transport.Close()
				return nil, TopologyConfig{}, declErr
			}
		}
		pool <- ch
	}
	return transport, topology, nil
}

// openConfirmChannel 在既有 AMQP 连接上创建单个开启 publisher confirm 模式的发布通道。
func openConfirmChannel(conn *amqp091.Connection) (*amqp091.Channel, error) {
	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("open rabbitmq channel: %w", err)
	}
	if err = ch.Confirm(false); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("enable publisher confirms: %w", err)
	}
	return ch, nil
}

// PublishConfirmed 从有界通道池借用独立 Confirm 通道并发发布持久化消息并等待 broker 确认。
func (transport *rabbitTransport) PublishConfirmed(ctx context.Context, exchange, key string, message amqp091.Publishing) error {
	ch, err := transport.borrowPublishChannel(ctx)
	if err != nil {
		return err
	}
	broken := false
	defer func() {
		transport.returnPublishChannel(ch, broken)
	}()

	confirmation, err := ch.PublishWithDeferredConfirmWithContext(ctx, exchange, key, false, false, message)
	if err != nil {
		broken = true
		return err
	}
	acknowledged, err := confirmation.WaitContext(ctx)
	if err != nil {
		broken = true
		return err
	}
	if !acknowledged {
		return fmt.Errorf("broker rejected message %s", message.MessageId)
	}
	return nil
}

// borrowPublishChannel 按上下文从发布通道池借用可用通道，若池中通道已关闭则自动重建。
func (transport *rabbitTransport) borrowPublishChannel(ctx context.Context) (*amqp091.Channel, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case ch, ok := <-transport.pubPool:
		if !ok {
			return nil, fmt.Errorf("rabbitmq transport closed")
		}
		if ch != nil && !ch.IsClosed() {
			return ch, nil
		}
		reopened, err := openConfirmChannel(transport.connection)
		if err != nil {
			transport.returnPublishChannel(nil, true)
			return nil, err
		}
		return reopened, nil
	}
}

// returnPublishChannel 将使用完毕的通道归还至池中；异常通道自动关闭并放回占位以便下次懒重建。
func (transport *rabbitTransport) returnPublishChannel(ch *amqp091.Channel, broken bool) {
	if broken && ch != nil {
		_ = ch.Close()
		ch = nil
	}
	transport.mutex.Lock()
	closed := transport.closed
	transport.mutex.Unlock()
	if closed {
		if ch != nil {
			_ = ch.Close()
		}
		return
	}
	transport.pubPool <- ch
}

// Consume 默认消费产品共用工作队列，兼容旧调用方。
func (transport *rabbitTransport) Consume(ctx context.Context) (<-chan amqp091.Delivery, error) {
	return transport.ConsumeQueue(ctx, transport.topology.Product.WorkQueue, transport.topology.Product.QoS)
}

// ConsumeQueue 按指定队列名和 QoS 创建独立 AMQP 消费通道并开启手动确认模式。
func (transport *rabbitTransport) ConsumeQueue(ctx context.Context, queueName string, qos int) (<-chan amqp091.Delivery, error) {
	channel, err := transport.connection.Channel()
	if err != nil {
		return nil, fmt.Errorf("open consumer channel: %w", err)
	}
	if qos <= 0 {
		qos = 10
	}
	if err = channel.Qos(qos, 0, false); err != nil {
		_ = channel.Close()
		return nil, fmt.Errorf("set consumer qos: %w", err)
	}
	deliveries, err := channel.ConsumeWithContext(ctx, queueName, "", false, false, false, false, nil)
	if err != nil {
		_ = channel.Close()
		return nil, fmt.Errorf("consume queue %q: %w", queueName, err)
	}
	transport.mutex.Lock()
	transport.consumers = append(transport.consumers, channel)
	transport.mutex.Unlock()
	return deliveries, nil
}

// Close 依次关闭所有消费者通道、发布通道池与底层连接。
func (transport *rabbitTransport) Close() error {
	transport.mutex.Lock()
	if transport.closed {
		transport.mutex.Unlock()
		return nil
	}
	transport.closed = true
	consumers := transport.consumers
	transport.consumers = nil
	transport.mutex.Unlock()

	for _, channel := range consumers {
		_ = channel.Close()
	}
	for {
		select {
		case ch := <-transport.pubPool:
			if ch != nil {
				_ = ch.Close()
			}
		default:
			if transport.connection != nil {
				return transport.connection.Close()
			}
			return nil
		}
	}
}
