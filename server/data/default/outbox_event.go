package data

import (
	"context"
	stdsql "database/sql"
	"fmt"
	"time"

	"project.com/data/default/ent"
	"project.com/data/default/ent/outboxevent"
	sharedmodel "project.com/model"
)

// OutboxRecord 表示从主库 outbox_events 领取的一条待补发记录。
type OutboxRecord struct {
	ID          int
	MessageID   string
	EventType   string
	ProductID   *int
	Exchange    string
	RoutingKey  string
	Headers     string
	Body        string
	Source      string
	Status      int
	Attempts    int
	NextRetryAt time.Time
	LastError   string
	CreatedAt   time.Time
}

// OutboxStatGroup 表示按产品 ID 与失败来源聚合的 Outbox 统计结果。
type OutboxStatGroup struct {
	ProductID     *int
	Source        string
	PendingCount  int
	DeadCount     int
	OldestPending *time.Time
}

// OutboxEventProvider 独占主库 outbox_events 表的失败写入、加锁领取、状态更新与分批清理操作。
type OutboxEventProvider struct{ data *Data }

// NewOutboxEventProvider 创建主库失败兜底 Outbox 数据访问 Provider。
func NewOutboxEventProvider(data *Data) *OutboxEventProvider {
	return &OutboxEventProvider{data: data}
}

// Insert 写入一条 RabbitMQ 发送失败兜底记录；若相同 (message_id, source) 已存在则幂等忽略。
func (p *OutboxEventProvider) Insert(ctx context.Context, record OutboxRecord) error {
	builder := p.data.client.OutboxEvent.Create().
		SetMessageID(record.MessageID).
		SetEventType(record.EventType).
		SetExchange(record.Exchange).
		SetRoutingKey(record.RoutingKey).
		SetHeaders(record.Headers).
		SetBody(record.Body).
		SetSource(record.Source).
		SetStatus(sharedmodel.OutboxStatusPending).
		SetAttempts(0).
		SetNextRetryAt(time.Now()).
		SetLastError(truncateError(record.LastError))
	if record.ProductID != nil && *record.ProductID > 0 {
		builder.SetProductID(*record.ProductID)
	}
	if _, err := builder.Save(ctx); err != nil {
		if ent.IsConstraintError(err) {
			return nil
		}
		return err
	}
	return nil
}

const (
	// outboxMinLease 是单批 Outbox 领取的最小租约时长，避免短暂网络抖动导致过早被其他 Worker 抢占。
	outboxMinLease = 60 * time.Second
	// outboxMaxLease 是单批 Outbox 领取的最大租约时长上限。
	outboxMaxLease = 5 * time.Minute
	// outboxPerRecordLease 是按单批条数估算的每条记录预留发送时间。
	outboxPerRecordLease = 2 * time.Second
	// outboxLeaseSafetyMargin 是继续发送下一条记录前必须剩余的最小安全租约余量。
	outboxLeaseSafetyMargin = 15 * time.Second
)

// ClaimPendingAndProcess 采用两阶段短事务处理待补发记录：
// 阶段 1 在短事务内通过 FOR UPDATE SKIP LOCKED 抢占并写入微秒对齐租约后立即提交释放行锁；
// 阶段 2 在事务外执行 RabbitMQ 网络确认发送，发送前校验剩余租约，回写时以 status='pending' 且 next_retry_at=leaseUntil 做 CAS 校验，防止并发覆盖。
func (p *OutboxEventProvider) ClaimPendingAndProcess(ctx context.Context, limit int, fn func(context.Context, OutboxRecord) (sent bool, nextRetry time.Time, dead bool, lastErr string)) (int, error) {
	db := p.data.SQLDB()
	if db == nil {
		return 0, fmt.Errorf("master sql db is unavailable")
	}
	if limit <= 0 {
		limit = 100
	}
	lease := CalculateOutboxLease(limit)
	records, leaseUntil, err := p.claimBatchWithLease(ctx, db, limit, lease)
	if err != nil || len(records) == 0 {
		return 0, err
	}

	processed := 0
	for _, rec := range records {
		if time.Until(leaseUntil) < outboxLeaseSafetyMargin {
			break
		}
		sent, nextRetry, dead, lastErr := fn(ctx, rec)
		input := outboxFinalizeInput{
			ID:         rec.ID,
			LeaseUntil: leaseUntil,
			Sent:       sent,
			NextRetry:  nextRetry,
			Dead:       dead,
			LastError:  lastErr,
		}
		if err = p.finalizeClaimedRecord(ctx, db, input); err != nil {
			return processed, err
		}
		processed++
	}
	return processed, nil
}

// outboxFinalizeInput 封装单条已领取 Outbox 记录的租约回写参数。
type outboxFinalizeInput struct {
	ID         int
	LeaseUntil time.Time
	Sent       bool
	NextRetry  time.Time
	Dead       bool
	LastError  string
}

// CalculateOutboxLease 根据单批领取上限计算合理的租约时长（最小 60 秒、每条 2 秒、上限 5 分钟）。
func CalculateOutboxLease(limit int) time.Duration {
	if limit <= 0 {
		return outboxMinLease
	}
	lease := time.Duration(limit) * outboxPerRecordLease
	if lease < outboxMinLease {
		return outboxMinLease
	}
	if lease > outboxMaxLease {
		return outboxMaxLease
	}
	return lease
}

// finalizeClaimedRecord 按租约归属 CAS 条件回写单条 Outbox 记录状态，避免超时后覆盖其他 Worker 已完成的更新。
func (p *OutboxEventProvider) finalizeClaimedRecord(ctx context.Context, db *stdsql.DB, input outboxFinalizeInput) error {
	if input.Sent {
		_, err := db.ExecContext(
			ctx,
			`UPDATE outbox_events
			 SET status = $1, sent_at = $2, last_error = ''
			 WHERE id = $3 AND status = $4 AND next_retry_at = $5`,
			sharedmodel.OutboxStatusSent, time.Now().UTC(), input.ID, sharedmodel.OutboxStatusPending, input.LeaseUntil,
		)
		return err
	}
	nextStatus := sharedmodel.OutboxStatusPending
	if input.Dead {
		nextStatus = sharedmodel.OutboxStatusDead
	}
	_, err := db.ExecContext(
		ctx,
		`UPDATE outbox_events
		 SET status = $1, attempts = attempts + 1, next_retry_at = $2, last_error = $3
		 WHERE id = $4 AND status = $5 AND next_retry_at = $6`,
		nextStatus, input.NextRetry.UTC().Truncate(time.Microsecond), truncateError(input.LastError), input.ID, sharedmodel.OutboxStatusPending, input.LeaseUntil,
	)
	return err
}

// claimBatchWithLease 在极短事务内抢占一批到期 pending 记录并设置微秒对齐临时租约，防止多 Worker 重复领取且不阻塞网络 I/O。
func (p *OutboxEventProvider) claimBatchWithLease(ctx context.Context, db *stdsql.DB, limit int, lease time.Duration) ([]OutboxRecord, time.Time, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	rows, err := tx.QueryContext(
		ctx,
		`SELECT id, message_id, event_type, product_id, exchange, routing_key, headers, body, source, status, attempts, next_retry_at, last_error, created_at
		 FROM outbox_events
		 WHERE status = $1 AND next_retry_at <= $2
		 ORDER BY id ASC
		 LIMIT $3
		 FOR UPDATE SKIP LOCKED`,
		sharedmodel.OutboxStatusPending,
		now,
		limit,
	)
	if err != nil {
		return nil, time.Time{}, err
	}
	var records []OutboxRecord
	for rows.Next() {
		var rec OutboxRecord
		var productID stdsql.NullInt64
		if scanErr := rows.Scan(
			&rec.ID, &rec.MessageID, &rec.EventType, &productID,
			&rec.Exchange, &rec.RoutingKey, &rec.Headers, &rec.Body,
			&rec.Source, &rec.Status, &rec.Attempts, &rec.NextRetryAt,
			&rec.LastError, &rec.CreatedAt,
		); scanErr != nil {
			_ = rows.Close()
			return nil, time.Time{}, scanErr
		}
		if productID.Valid {
			val := int(productID.Int64)
			rec.ProductID = &val
		}
		records = append(records, rec)
	}
	if err = rows.Err(); err != nil {
		_ = rows.Close()
		return nil, time.Time{}, err
	}
	_ = rows.Close()

	leaseUntil := now.Add(lease).Truncate(time.Microsecond)
	for _, rec := range records {
		if _, err = tx.ExecContext(ctx, `UPDATE outbox_events SET next_retry_at = $1 WHERE id = $2`, leaseUntil, rec.ID); err != nil {
			return nil, time.Time{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, time.Time{}, err
	}
	return records, leaseUntil, nil
}

// RequeueByID 将指定 ID 的 dead 记录重置为 pending，重新交由补发程序发送。
func (p *OutboxEventProvider) RequeueByID(ctx context.Context, id int) (int, error) {
	return p.data.client.OutboxEvent.Update().
		Where(outboxevent.IDEQ(id), outboxevent.StatusEQ(sharedmodel.OutboxStatusDead)).
		SetStatus(sharedmodel.OutboxStatusPending).
		SetAttempts(0).
		SetNextRetryAt(time.Now()).
		SetLastError("").
		Save(ctx)
}

// RequeueDead 按可选产品 ID 批量将 dead 记录重置为 pending，重新交由补发程序发送。
func (p *OutboxEventProvider) RequeueDead(ctx context.Context, productID *int) (int, error) {
	upd := p.data.client.OutboxEvent.Update().Where(outboxevent.StatusEQ(sharedmodel.OutboxStatusDead))
	if productID != nil && *productID > 0 {
		upd = upd.Where(outboxevent.ProductIDEQ(*productID))
	}
	return upd.SetStatus(sharedmodel.OutboxStatusPending).SetAttempts(0).SetNextRetryAt(time.Now()).SetLastError("").Save(ctx)
}

// PurgeSentBatch 分批删除超过保留期的已发送记录（仅删 sent，保留 pending 与 dead），避免单次大事务锁表。
func (p *OutboxEventProvider) PurgeSentBatch(ctx context.Context, before time.Time, batchSize int) (int64, error) {
	db := p.data.SQLDB()
	if db == nil {
		return 0, fmt.Errorf("master sql db is unavailable")
	}
	if batchSize <= 0 {
		batchSize = 1000
	}
	res, err := db.ExecContext(
		ctx,
		`DELETE FROM outbox_events
		 WHERE id IN (
			SELECT id FROM outbox_events
			WHERE status = $1 AND sent_at IS NOT NULL AND sent_at < $2
			ORDER BY id ASC
			LIMIT $3
		 )`,
		sharedmodel.OutboxStatusSent,
		before,
		batchSize,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// WithPurgeLock 使用 PostgreSQL 会话级咨询锁保证多 Worker 实例同一时刻仅有一个执行每周清理任务。
func (p *OutboxEventProvider) WithPurgeLock(ctx context.Context, lockName string, fn func(context.Context) error) (bool, error) {
	db := p.data.SQLDB()
	if db == nil {
		return false, fmt.Errorf("master sql db is unavailable")
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = conn.Close() }()

	var acquired bool
	if err = conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(hashtext($1))`, lockName).Scan(&acquired); err != nil {
		return false, err
	}
	if !acquired {
		return false, nil
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(releaseCtx, `SELECT pg_advisory_unlock(hashtext($1))`, lockName)
	}()
	return true, fn(ctx)
}

// Stats 按 product_id 与 source 聚合统计 pending/dead 数量及最旧待发送时间。
func (p *OutboxEventProvider) Stats(ctx context.Context, productID *int) ([]OutboxStatGroup, error) {
	db := p.data.SQLDB()
	if db == nil {
		return nil, fmt.Errorf("master sql db is unavailable")
	}
	query := `SELECT product_id, source,
		SUM(CASE WHEN status = $1 THEN 1 ELSE 0 END) AS pending_count,
		SUM(CASE WHEN status = $2 THEN 1 ELSE 0 END) AS dead_count,
		MIN(CASE WHEN status = $1 THEN created_at ELSE NULL END) AS oldest_pending
		FROM outbox_events`
	args := []any{sharedmodel.OutboxStatusPending, sharedmodel.OutboxStatusDead}
	if productID != nil && *productID > 0 {
		query += ` WHERE product_id = $3`
		args = append(args, *productID)
	}
	query += ` GROUP BY product_id, source ORDER BY product_id ASC, source ASC`
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var groups []OutboxStatGroup
	for rows.Next() {
		var group OutboxStatGroup
		var pid stdsql.NullInt64
		var oldest stdsql.NullTime
		if err = rows.Scan(&pid, &group.Source, &group.PendingCount, &group.DeadCount, &oldest); err != nil {
			return nil, err
		}
		if pid.Valid {
			val := int(pid.Int64)
			group.ProductID = &val
		}
		if oldest.Valid {
			t := oldest.Time
			group.OldestPending = &t
		}
		groups = append(groups, group)
	}
	return groups, rows.Err()
}

// truncateError 限制错误信息长度以适配数据库字段上限。
func truncateError(message string) string {
	if len(message) > 500 {
		return message[:500]
	}
	return message
}
