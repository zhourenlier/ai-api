// Package bridge 提供主库 Provider 向基础设施窄接口的跨服务共享适配器，消除 admin/api/worker 重复代码。
package bridge

import (
	"context"
	"log/slog"

	"project.com/conf"
	defaultdata "project.com/data/default"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
)

// OutboxStoreAdapter 将主库 OutboxEventProvider 适配为 pkg/messaging.FailedMessageStore 窄接口。
type OutboxStoreAdapter struct {
	outbox *defaultdata.OutboxEventProvider
}

// NewOutboxStoreAdapter 创建跨服务共享的失败兜底 Outbox 存储适配器。
func NewOutboxStoreAdapter(outbox *defaultdata.OutboxEventProvider) messaging.FailedMessageStore {
	return &OutboxStoreAdapter{outbox: outbox}
}

// SaveFailedMessage 将发送或重试投递失败的消息写入主库唯一 outbox_events 表。
func (a *OutboxStoreAdapter) SaveFailedMessage(ctx context.Context, msg messaging.FailedMessage) error {
	return a.outbox.Insert(ctx, defaultdata.OutboxRecord{
		MessageID:  msg.MessageID,
		EventType:  msg.EventType,
		ProductID:  msg.ProductID,
		Exchange:   msg.Exchange,
		RoutingKey: msg.RoutingKey,
		Headers:    msg.Headers,
		Body:       msg.Body,
		Source:     msg.Source,
		LastError:  msg.LastError,
	})
}

// NewFallbackPublisher 创建带主库 Outbox 兜底的统一消息发布器；RabbitMQ 暂不可用时允许进程继续启动并自动落盘 Outbox。
func NewFallbackPublisher(config *conf.Configs, store messaging.FailedMessageStore, logger *slog.Logger, metrics *observability.Metrics) (*messaging.Publisher, func()) {
	var client *messaging.Client
	cleanup := func() {}
	if config != nil && config.RabbitMQ.Source != "" {
		c, closeClient, err := messaging.New(config, logger, metrics)
		if err != nil {
			if logger != nil {
				logger.Warn("rabbitmq unavailable at startup, fallback to master outbox", "service", config.Server.Service, "error", err)
			}
		} else {
			client = c
			cleanup = closeClient
		}
	}
	pub := messaging.NewPublisher(client, store, logger, metrics)
	if config != nil {
		pub.SetPrefix(config.RabbitMQ.Prefix)
	}
	return pub, cleanup
}
