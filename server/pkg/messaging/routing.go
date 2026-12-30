package messaging

import (
	"fmt"
	"strings"

	"project.com/conf"
	sharedmodel "project.com/model"
)

const (
	// DomainPlatform 表示平台级慢任务通道域（如建库与迁移）。
	DomainPlatform = "platform"
	// DomainProduct 表示产品级业务消息共用通道域。
	DomainProduct = "product"
	// DomainSMS 表示独立短信下发通道域（与平台及产品队列物理隔离）。
	DomainSMS = "sms"
	// DomainEmail 表示独立邮件下发通道域（与平台、产品及短信队列物理隔离）。
	DomainEmail = "email"
	// DomainPoints 表示独立会员积分扣减、回退与发放通道域（高吞吐隔离消费）。
	DomainPoints = "points"
	// QueueModeShared 表示产品走共用队列（product.shared.<key>.*）。
	QueueModeShared = sharedmodel.ProductQueueModeShared
	// QueueModeDedicated 表示产品走独享队列（product.dedicated.<key>.*）。
	QueueModeDedicated = sharedmodel.ProductQueueModeDedicated
)

// NormalizePrefix 规整配置前缀，去除首尾空格与冗余分隔符，保证队列与交换机命名统一使用点号分隔。
func NormalizePrefix(prefix string) string {
	cleaned := strings.TrimSpace(prefix)
	cleaned = strings.TrimRight(cleaned, "._-")
	if cleaned == "" {
		return "project"
	}
	return cleaned
}

// ExchangeName 返回统一的 topic 交换机名称（{prefix}.events）。
func ExchangeName(prefix string) string {
	return NormalizePrefix(prefix) + ".events"
}

// DelayedExchangeName 返回基于 rabbitmq_delayed_message_exchange 插件的统一延迟交换机名称（{prefix}.events.delayed）。
func DelayedExchangeName(prefix string) string {
	return NormalizePrefix(prefix) + ".events.delayed"
}

// WorkQueueName 返回指定业务域的工作队列名称（{prefix}.{domain}.worker）。
func WorkQueueName(prefix, domain string) string {
	return fmt.Sprintf("%s.%s.worker", NormalizePrefix(prefix), domain)
}

// RetryQueueName 返回指定工作队列专属的重试队列名称。
func RetryQueueName(workQueue string) string {
	return workQueue + ".retry"
}

// DeadQueueName 返回指定工作队列专属的死信队列名称。
func DeadQueueName(workQueue string) string {
	return workQueue + ".dead"
}

// BuildRoutingKey 按事件类型与队列模式构造 AMQP 路由键：
// 平台/短信/邮件事件保持各自前缀路由键；
// 积分事件生成 points.<shared|dedicated>.<productKey>.<suffix>（匹配 points.# 且预留按产品拆队列能力）；
// 产品事件生成 product.<shared|dedicated>.<productKey>.<entity>.<action>。
func BuildRoutingKey(eventType, queueMode, productKey string) (string, error) {
	if strings.HasPrefix(eventType, "platform.") ||
		strings.HasPrefix(eventType, "sms.") ||
		strings.HasPrefix(eventType, "email.") {
		return eventType, nil
	}
	if strings.HasPrefix(eventType, "points.") {
		suffix := strings.TrimPrefix(eventType, "points.")
		if suffix == "" {
			return "", fmt.Errorf("invalid points event type %q", eventType)
		}
		if !conf.IsValidProductKey(productKey) {
			return eventType, nil
		}
		mode := queueMode
		if mode == "" {
			mode = QueueModeShared
		}
		if mode != QueueModeShared && mode != QueueModeDedicated {
			return "", fmt.Errorf("invalid queue mode %q", mode)
		}
		return fmt.Sprintf("points.%s.%s.%s", mode, productKey, suffix), nil
	}
	if strings.HasPrefix(eventType, "product.") {
		if !conf.IsValidProductKey(productKey) {
			return "", fmt.Errorf("product event %q requires valid productKey", eventType)
		}
		mode := queueMode
		if mode == "" {
			mode = QueueModeShared
		}
		if mode != QueueModeShared && mode != QueueModeDedicated {
			return "", fmt.Errorf("invalid queue mode %q", mode)
		}
		suffix := strings.TrimPrefix(eventType, "product.")
		if suffix == "" {
			return "", fmt.Errorf("invalid product event type %q", eventType)
		}
		return fmt.Sprintf("product.%s.%s.%s", mode, productKey, suffix), nil
	}
	return eventType, nil
}
