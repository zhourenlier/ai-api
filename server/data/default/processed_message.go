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

// PurgeBefore 按 processed_at 索引分批删除早于 cutoff 的主库历史消费幂等记录，返回本批删除行数。
func (p *ProcessedMessageProvider) PurgeBefore(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
	if limit <= 0 {
		limit = 1000
	}
	if p.data != nil && p.data.sqlDB != nil {
		res, err := p.data.sqlDB.ExecContext(
			ctx,
			`DELETE FROM "processed_messages"
			 WHERE "id" IN (
				SELECT "id"
				FROM "processed_messages"
				WHERE "processed_at" < $1
				ORDER BY "processed_at" ASC
				LIMIT $2
			 )`,
			cutoff,
			limit,
		)
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	}
	ids, err := p.data.client.ProcessedMessage.Query().
		Where(processedmessage.ProcessedAtLT(cutoff)).
		Order(ent.Asc(processedmessage.FieldProcessedAt)).
		Limit(limit).
		IDs(ctx)
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	deleted, err := p.data.client.ProcessedMessage.Delete().
		Where(processedmessage.IDIn(ids...)).
		Exec(ctx)
	return int64(deleted), err
}
