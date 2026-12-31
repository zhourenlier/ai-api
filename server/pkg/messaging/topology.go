package messaging

import (
	"fmt"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"project.com/conf"
)

// RetryTier 描述多级阶梯重试队列的名称与对应延时 TTL。
type RetryTier struct {
	Queue string
	TTL   time.Duration
}

// QueueSpec 描述单个业务域工作队列及其专属重试队列、可选阶梯重试队列与死信队列的完整拓扑规格。
type QueueSpec struct {
	Domain          string
	WorkQueue       string
	RetryQueue      string
	ExtraRetryTiers []RetryTier
	DeadQueue       string
	BindingKey      string
	QoS             int
	Consumers       int
	RetryTTL        time.Duration
	MaxAttempts     int
}

// RetryTierForAttempt 按当前已重试次数（首投失败为 0）返回本次应投递的重试队列名与延迟时长。
func (s QueueSpec) RetryTierForAttempt(attempt int) (string, time.Duration) {
	if attempt <= 0 || len(s.ExtraRetryTiers) == 0 {
		return s.RetryQueue, s.RetryTTL
	}
	idx := attempt - 1
	if idx >= len(s.ExtraRetryTiers) {
		idx = len(s.ExtraRetryTiers) - 1
	}
	return s.ExtraRetryTiers[idx].Queue, s.ExtraRetryTiers[idx].TTL
}

// TopologyConfig 聚合主 topic 交换机、可选延迟交换机与各通道队列规格。
type TopologyConfig struct {
	Exchange               string
	DelayedExchange        string
	DelayedExchangeEnabled bool
	Platform               QueueSpec
	Product                QueueSpec
	SMS                    QueueSpec
	Email                  QueueSpec
	Points                 QueueSpec
}

// AllQueues 返回当前拓扑中注册的全部工作队列规格列表。
func (t TopologyConfig) AllQueues() []QueueSpec {
	return []QueueSpec{t.Platform, t.Product, t.SMS, t.Email, t.Points}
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

// buildQueueSpec 根据配置与默认值构建单个工作/重试/死信队列拓扑规格。
func buildQueueSpec(prefix, domain, bindingKey string, cfg, defaults conf.QueueConfig) QueueSpec {
	workQueue := WorkQueueName(prefix, domain)
	retryTTL := cfg.RetryTTL
	if retryTTL <= 0 {
		retryTTL = defaults.RetryTTL
	}
	qos := cfg.QoS
	if qos <= 0 {
		qos = defaults.QoS
	}
	consumers := cfg.Consumers
	if consumers <= 0 {
		consumers = defaults.Consumers
	}
	maxAttempts := cfg.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaults.MaxAttempts
	}
	return QueueSpec{
		Domain:      domain,
		WorkQueue:   workQueue,
		RetryQueue:  RetryQueueName(workQueue),
		DeadQueue:   DeadQueueName(workQueue),
		BindingKey:  bindingKey,
		QoS:         qos,
		Consumers:   consumers,
		RetryTTL:    retryTTL,
		MaxAttempts: maxAttempts,
	}
}

// BuildTopology 根据配置生成标准化的多通道工作队列拓扑规格（platform / product / sms / email）。
func BuildTopology(cfg conf.RabbitMQ) TopologyConfig {
	prefix := NormalizePrefix(cfg.Prefix)
	return TopologyConfig{
		Exchange:               ExchangeName(prefix),
		DelayedExchange:        DelayedExchangeName(prefix),
		DelayedExchangeEnabled: cfg.DelayedExchangeEnabled,
		Platform: buildQueueSpec(prefix, DomainPlatform, "platform.#", cfg.Queues.Platform, conf.QueueConfig{
			QoS: 1, Consumers: 1, RetryTTL: 60 * time.Second, MaxAttempts: 10,
		}),
		Product: buildQueueSpec(prefix, DomainProduct, "product.shared.#", cfg.Queues.Product, conf.QueueConfig{
			QoS: 10, Consumers: 4, RetryTTL: 30 * time.Second, MaxAttempts: 5,
		}),
		SMS: withTieredRetries(buildQueueSpec(prefix, DomainSMS, "sms.#", cfg.Queues.SMS, conf.QueueConfig{
			QoS: 10, Consumers: 2, RetryTTL: 15 * time.Second, MaxAttempts: 3,
		})),
		Email: buildQueueSpec(prefix, DomainEmail, "email.#", cfg.Queues.Email, conf.QueueConfig{
			QoS: 10, Consumers: 2, RetryTTL: 15 * time.Second, MaxAttempts: 3,
		}),
		Points: buildQueueSpec(prefix, DomainPoints, "points.shared.#", cfg.Queues.Points, conf.QueueConfig{
			QoS: 20, Consumers: 4, RetryTTL: 10 * time.Second, MaxAttempts: 5,
		}),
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
	for _, tier := range spec.ExtraRetryTiers {
		tierArgs := amqp091.Table{
			"x-dead-letter-exchange":    "",
			"x-dead-letter-routing-key": spec.WorkQueue,
			"x-message-ttl":             int32(tier.TTL.Milliseconds()),
		}
		if _, err := ch.QueueDeclare(tier.Queue, true, false, false, false, tierArgs); err != nil {
			return fmt.Errorf("declare tiered retry queue %q: %w", tier.Queue, err)
		}
	}
	return nil
}

// withTieredRetries 在不改动既有 .retry 队列声明参数的前提下，为短信通道追加 2× 与 4× 指数退避重试队列。
func withTieredRetries(spec QueueSpec) QueueSpec {
	spec.ExtraRetryTiers = []RetryTier{
		{Queue: spec.RetryQueue + ".2", TTL: 2 * spec.RetryTTL},
		{Queue: spec.RetryQueue + ".3", TTL: 4 * spec.RetryTTL},
	}
	return spec
}
