package messaging

import (
	"fmt"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"project.com/conf"
)

// QueueSpec 描述单个业务域工作队列及其专属重试队列、死信队列的完整拓扑规格。
type QueueSpec struct {
	Domain      string
	WorkQueue   string
	RetryQueue  string
	DeadQueue   string
	BindingKey  string
	QoS         int
	Consumers   int
	RetryTTL    time.Duration
	MaxAttempts int
}

// TopologyConfig 聚合主 topic 交换机、可选延迟交换机与各通道队列规格。
type TopologyConfig struct {
	Exchange               string
	DelayedExchange        string
	DelayedExchangeEnabled bool
	Platform               QueueSpec
	Product                QueueSpec
}

// AllQueues 返回当前拓扑中注册的全部工作队列规格列表。
func (t TopologyConfig) AllQueues() []QueueSpec {
	return []QueueSpec{t.Platform, t.Product}
}

// QueueByName 按队列领域别名（platform/product）或完整工作队列名解析目标队列规格。
func (t TopologyConfig) QueueByName(target string) (QueueSpec, bool) {
	for _, spec := range t.AllQueues() {
		if target == spec.Domain || target == spec.WorkQueue {
			return spec, true
		}
	}
	return QueueSpec{}, false
}

// BuildTopology 根据配置生成标准化的双共用队列拓扑规格。
func BuildTopology(cfg conf.RabbitMQ) TopologyConfig {
	prefix := NormalizePrefix(cfg.Prefix)
	platformWork := WorkQueueName(prefix, DomainPlatform)
	productWork := WorkQueueName(prefix, DomainProduct)

	platformTTL := cfg.Queues.Platform.RetryTTL
	if platformTTL <= 0 {
		platformTTL = 60 * time.Second
	}
	productTTL := cfg.Queues.Product.RetryTTL
	if productTTL <= 0 {
		productTTL = 30 * time.Second
	}
	platformQoS := cfg.Queues.Platform.QoS
	if platformQoS <= 0 {
		platformQoS = 1
	}
	productQoS := cfg.Queues.Product.QoS
	if productQoS <= 0 {
		productQoS = 10
	}
	platformConsumers := cfg.Queues.Platform.Consumers
	if platformConsumers <= 0 {
		platformConsumers = 1
	}
	productConsumers := cfg.Queues.Product.Consumers
	if productConsumers <= 0 {
		productConsumers = 4
	}
	platformMax := cfg.Queues.Platform.MaxAttempts
	if platformMax <= 0 {
		platformMax = 10
	}
	productMax := cfg.Queues.Product.MaxAttempts
	if productMax <= 0 {
		productMax = 5
	}

	return TopologyConfig{
		Exchange:               ExchangeName(prefix),
		DelayedExchange:        DelayedExchangeName(prefix),
		DelayedExchangeEnabled: cfg.DelayedExchangeEnabled,
		Platform: QueueSpec{
			Domain:      DomainPlatform,
			WorkQueue:   platformWork,
			RetryQueue:  RetryQueueName(platformWork),
			DeadQueue:   DeadQueueName(platformWork),
			BindingKey:  "platform.#",
			QoS:         platformQoS,
			Consumers:   platformConsumers,
			RetryTTL:    platformTTL,
			MaxAttempts: platformMax,
		},
		Product: QueueSpec{
			Domain:      DomainProduct,
			WorkQueue:   productWork,
			RetryQueue:  RetryQueueName(productWork),
			DeadQueue:   DeadQueueName(productWork),
			BindingKey:  "product.shared.#",
			QoS:         productQoS,
			Consumers:   productConsumers,
			RetryTTL:    productTTL,
			MaxAttempts: productMax,
		},
	}
}

// declareTopology 幂等声明主 topic 交换机、可选延迟交换机及所有注册通道的工作/重试/死信队列。
// 关键约束：重试队列与死信队列均通过默认交换机 "" 按队列名直达，彻底避免重试消息重新广播到其他队列。
func declareTopology(ch *amqp091.Channel, topology TopologyConfig) error {
	if err := ch.ExchangeDeclare(topology.Exchange, "topic", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare events exchange %q: %w", topology.Exchange, err)
	}
	delayedExchange := ""
	if topology.DelayedExchangeEnabled && topology.DelayedExchange != "" {
		delayedArgs := amqp091.Table{"x-delayed-type": "topic"}
		if err := ch.ExchangeDeclare(topology.DelayedExchange, "x-delayed-message", true, false, false, false, delayedArgs); err != nil {
			return fmt.Errorf("declare delayed exchange %q (requires rabbitmq_delayed_message_exchange plugin): %w", topology.DelayedExchange, err)
		}
		delayedExchange = topology.DelayedExchange
	}
	for _, spec := range topology.AllQueues() {
		if err := declareQueueGroup(ch, topology.Exchange, delayedExchange, spec); err != nil {
			return err
		}
	}
	return nil
}

// declareQueueGroup 声明单个通道的工作队列、专属死信队列与专属延时重试队列；若启用延迟交换机则自动同步绑定。
func declareQueueGroup(ch *amqp091.Channel, exchange, delayedExchange string, spec QueueSpec) error {
	if _, err := ch.QueueDeclare(spec.DeadQueue, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare dead queue %q: %w", spec.DeadQueue, err)
	}
	workArgs := amqp091.Table{
		"x-dead-letter-exchange":    "",
		"x-dead-letter-routing-key": spec.DeadQueue,
	}
	if _, err := ch.QueueDeclare(spec.WorkQueue, true, false, false, false, workArgs); err != nil {
		return fmt.Errorf("declare work queue %q: %w", spec.WorkQueue, err)
	}
	if err := ch.QueueBind(spec.WorkQueue, spec.BindingKey, exchange, false, nil); err != nil {
		return fmt.Errorf("bind work queue %q to %q: %w", spec.WorkQueue, spec.BindingKey, err)
	}
	if delayedExchange != "" {
		if err := ch.QueueBind(spec.WorkQueue, spec.BindingKey, delayedExchange, false, nil); err != nil {
			return fmt.Errorf("bind work queue %q to delayed exchange %q: %w", spec.WorkQueue, delayedExchange, err)
		}
	}
	retryArgs := amqp091.Table{
		"x-dead-letter-exchange":    "",
		"x-dead-letter-routing-key": spec.WorkQueue,
		"x-message-ttl":             int32(spec.RetryTTL.Milliseconds()),
	}
	if _, err := ch.QueueDeclare(spec.RetryQueue, true, false, false, false, retryArgs); err != nil {
		return fmt.Errorf("declare retry queue %q: %w", spec.RetryQueue, err)
	}
	return nil
}
