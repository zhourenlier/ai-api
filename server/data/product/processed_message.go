package product

import (
	"context"
	"time"

	"project.com/data/product/ent"
	"project.com/data/product/ent/processedmessage"
)

// ProcessedMessageProvider 独占单个产品子库中 processed_messages 表的幂等检查与写入。
type ProcessedMessageProvider struct{ client *ent.Client }

// IsProcessed 查询当前产品子库中指定消费者是否已成功处理该消息。
func (p *ProcessedMessageProvider) IsProcessed(ctx context.Context, consumer, messageID string) (bool, error) {
	return p.client.ProcessedMessage.Query().
		Where(processedmessage.ConsumerEQ(consumer), processedmessage.MessageIDEQ(messageID)).
		Exist(ctx)
}

// MarkProcessed 在产品子库同库事务中写入幂等记录；并发重复写入返回 false 而不视为错误。
func (p *ProcessedMessageProvider) MarkProcessed(ctx context.Context, consumer, messageID string) (bool, error) {
	_, err := p.client.ProcessedMessage.Create().
		SetConsumer(consumer).
		SetMessageID(messageID).
		SetProcessedAt(time.Now()).
		Save(ctx)
	if ent.IsConstraintError(err) {
		return false, nil
	}
	return err == nil, err
}
