package product

import (
	"context"
	stdsql "database/sql"
	"time"

	"project.com/data/product/ent"
	"project.com/data/product/ent/processedmessage"
)

// ProcessedMessageProvider 独占单个产品子库中 processed_messages 表的幂等检查、写入与过期清理。
type ProcessedMessageProvider struct {
	client *ent.Client
	sqlDB  *stdsql.DB
}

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

// PurgeBefore 按 processed_at 索引分批删除早于 cutoff 的产品子库历史消费幂等记录，返回本批删除行数。
func (p *ProcessedMessageProvider) PurgeBefore(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
	if limit <= 0 {
		limit = 1000
	}
	if p.sqlDB != nil {
		res, err := p.sqlDB.ExecContext(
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
	ids, err := p.client.ProcessedMessage.Query().
		Where(processedmessage.ProcessedAtLT(cutoff)).
		Order(ent.Asc(processedmessage.FieldProcessedAt)).
		Limit(limit).
		IDs(ctx)
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	deleted, err := p.client.ProcessedMessage.Delete().
		Where(processedmessage.IDIn(ids...)).
		Exec(ctx)
	return int64(deleted), err
}
