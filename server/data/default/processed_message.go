package data

import (
	"context"
	"project.com/data/default/ent"
	"project.com/data/default/ent/processedmessage"
	"time"
)

type ProcessedMessageProvider struct{ data *Data }

// NewProcessedMessageProvider 创建已处理消息表的数据访问 Provider。
func NewProcessedMessageProvider(data *Data) *ProcessedMessageProvider {
	return &ProcessedMessageProvider{data: data}
}

// IsProcessed 查询指定消费者是否已经成功处理该消息。
func (p *ProcessedMessageProvider) IsProcessed(ctx context.Context, consumer, messageID string) (bool, error) {
	return p.data.client.ProcessedMessage.Query().Where(processedmessage.ConsumerEQ(consumer), processedmessage.MessageIDEQ(messageID)).Exist(ctx)
}

// MarkProcessed 仅在处理器成功后写入幂等标记；并发重复写返回 false。
func (p *ProcessedMessageProvider) MarkProcessed(ctx context.Context, consumer, messageID string) (bool, error) {
	_, err := p.data.client.ProcessedMessage.Create().SetConsumer(consumer).SetMessageID(messageID).SetProcessedAt(time.Now()).Save(ctx)
	if ent.IsConstraintError(err) {
		return false, nil
	}
	return err == nil, err
}

// BeginProcessing 保留旧调用兼容性，新 Worker 不得在处理前调用该方法。
func (p *ProcessedMessageProvider) BeginProcessing(ctx context.Context, consumer, messageID string) (bool, error) {
	return p.MarkProcessed(ctx, consumer, messageID)
}
