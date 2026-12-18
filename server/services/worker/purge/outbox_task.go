package purge

import (
	"context"
	"log/slog"
	"time"

	"project.com/pkg/observability"
)

// outboxPurgeTask 将主库 outbox_events 已发送记录分批清理封装为公共清理服务的标准 Task。
type outboxPurgeTask struct {
	store         Store
	retentionDays int
	batchSize     int
	batchPause    time.Duration
	logger        *slog.Logger
	metrics       *observability.Metrics
}

// newOutboxPurgeTask 创建主库 Outbox 历史已发送记录清理任务。
func newOutboxPurgeTask(store Store, retentionDays, batchSize int, batchPause time.Duration, logger *slog.Logger, metrics *observability.Metrics) Task {
	return &outboxPurgeTask{
		store:         store,
		retentionDays: retentionDays,
		batchSize:     batchSize,
		batchPause:    batchPause,
		logger:        logger,
		metrics:       metrics,
	}
}

// Name 返回主库 Outbox 清理任务在公共清理服务中的稳定名称。
func (t *outboxPurgeTask) Name() string {
	return "outbox_sent"
}

// Clean 分批删除超过保留期的已发送 Outbox 记录（保留 pending 与 dead），避免大事务锁表。
func (t *outboxPurgeTask) Clean(ctx context.Context) (int64, error) {
	var deletedTotal int64
	cutoff := time.Now().AddDate(0, 0, -t.retentionDays)
	t.logger.Info("housekeeping.purge.outbox_started", "cutoff", cutoff.Format(time.RFC3339), "batch_size", t.batchSize)
	for {
		if ctx.Err() != nil {
			return deletedTotal, ctx.Err()
		}
		deleted, batchErr := t.store.PurgeSentBatch(ctx, cutoff, t.batchSize)
		if batchErr != nil {
			return deletedTotal, batchErr
		}
		deletedTotal += deleted
		t.metrics.Add(observability.OutboxPurged, uint64(deleted))
		if deleted < int64(t.batchSize) {
			break
		}
		if t.batchPause > 0 {
			pauseTimer := time.NewTimer(t.batchPause)
			select {
			case <-ctx.Done():
				pauseTimer.Stop()
				return deletedTotal, ctx.Err()
			case <-pauseTimer.C:
			}
		}
	}
	return deletedTotal, nil
}
