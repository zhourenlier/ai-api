package worker

import (
	"context"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
)

const (
	defaultPointHistoryRetentionDays = 180
	defaultPointFreezeTimeoutHours   = 24
	maxPointHistoryPurgeRounds       = 50
)

// pointHistoryPurgeInput 封装积分 180 天冷数据物理清理与僵尸预冻结超时自动释放任务的依赖与阈值参数。
type pointHistoryPurgeInput struct {
	Products           *defaultdata.ProductProvider
	Manager            *productdata.ProductDBManager
	Cache              *redisx.Cache
	Metrics            *observability.Metrics
	RetentionDays      int
	FreezeTimeoutHours int
	BatchSize          int
	Logger             *slog.Logger
}

// pointHistoryPurgeTask 实现 purge.Task 接口：定时释放超时冻结单并分批物理清理超 180 天的终态操作单与死批次。
type pointHistoryPurgeTask struct {
	products           *defaultdata.ProductProvider
	manager            *productdata.ProductDBManager
	cache              *redisx.Cache
	metrics            *observability.Metrics
	retentionDays      int
	freezeTimeoutHours int
	batchSize          int
	logger             *slog.Logger
}

// newPointHistoryPurgeTask 创建积分历史冷数据清理与超时冻结自动释放任务。
func newPointHistoryPurgeTask(input pointHistoryPurgeInput) *pointHistoryPurgeTask {
	retentionDays := input.RetentionDays
	if retentionDays <= 0 {
		retentionDays = defaultPointHistoryRetentionDays
	}
	freezeTimeoutHours := input.FreezeTimeoutHours
	if freezeTimeoutHours <= 0 {
		freezeTimeoutHours = defaultPointFreezeTimeoutHours
	}
	batchSize := input.BatchSize
	if batchSize <= 0 {
		batchSize = 500
	}
	logger := input.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &pointHistoryPurgeTask{
		products:           input.Products,
		manager:            input.Manager,
		cache:              input.Cache,
		metrics:            input.Metrics,
		retentionDays:      retentionDays,
		freezeTimeoutHours: freezeTimeoutHours,
		batchSize:          batchSize,
		logger:             logger,
	}
}

// Name 返回该任务在公共清理调度器中的唯一标识名称。
func (t *pointHistoryPurgeTask) Name() string {
	return "point_history"
}

// Clean 遍历全部已建库迁移的产品子库，先释放超时未结算的僵尸预冻结单，再分批物理清理超保留期的终态操作单与普通临时死批次。
func (t *pointHistoryPurgeTask) Clean(ctx context.Context) (int64, error) {
	now := time.Now().UTC()
	freezeCutoff := now.Add(-time.Duration(t.freezeTimeoutHours) * time.Hour)
	historyCutoff := now.AddDate(0, 0, -t.retentionDays)

	return forEachReadyProductDB(ctx, t.products, t.manager, t.logger, "point history purge skipped product db", func(prodCtx context.Context, prod readyProductItem) (int64, error) {
		released := t.releaseTimedOutFreezes(prodCtx, prod.ID, prod.DB, freezeCutoff, now)
		purged := t.purgeHistoryRecords(prodCtx, prod.ID, prod.DB, historyCutoff)
		return released + purged, nil
	})
}

// releaseTimedOutFreezes 在单产品库分批自动解冻超过超时阈值的僵尸预冻结单并失效受影响用户缓存。
func (t *pointHistoryPurgeTask) releaseTimedOutFreezes(
	ctx context.Context,
	productID int,
	db *productdata.ProductData,
	cutoff, now time.Time,
) int64 {
	var total int64
	for round := 0; round < maxPointHistoryPurgeRounds; round++ {
		var count int64
		var users []int
		err := db.WithTx(ctx, func(tx *productdata.ProductData) error {
			var relErr error
			count, users, relErr = tx.ReleaseExpiredPointFreezesBatch(ctx, cutoff, now, t.batchSize)
			return relErr
		})
		if err != nil {
			t.logger.Warn("release expired point freezes failed", "product_id", productID, "error", err)
			break
		}
		total += count
		if count > 0 {
			t.metrics.Add(observability.PointFreezeTimeouts, uint64(count))
			t.invalidateUsersCache(ctx, productID, users)
		}
		if int(count) < t.batchSize {
			break
		}
	}
	return total
}

// purgeHistoryRecords 在单产品库分批物理清理超保留期的终态 user_point_ops 与死批次 user_points。
func (t *pointHistoryPurgeTask) purgeHistoryRecords(
	ctx context.Context,
	productID int,
	db *productdata.ProductData,
	cutoff time.Time,
) int64 {
	var total int64
	for round := 0; round < maxPointHistoryPurgeRounds; round++ {
		res, err := db.PurgePointHistoryBatch(ctx, cutoff, t.batchSize)
		if err != nil {
			t.logger.Warn("purge point history failed", "product_id", productID, "error", err)
			break
		}
		batchTotal := res.DeletedOps + res.DeletedBuckets
		total += batchTotal
		if batchTotal > 0 {
			t.metrics.Add(observability.PointHistoryPurged, uint64(batchTotal))
		}
		if int(res.DeletedOps) < t.batchSize && int(res.DeletedBuckets) < t.batchSize {
			break
		}
	}
	return total
}

// invalidateUsersCache 在超时冻结自动释放后主动清理受影响用户的 Redis 积分汇总缓存。
func (t *pointHistoryPurgeTask) invalidateUsersCache(ctx context.Context, productID int, userIDs []int) {
	if t.cache == nil || len(userIDs) == 0 {
		return
	}
	keys := make([]string, 0, len(userIDs))
	for _, uid := range userIDs {
		if uid > 0 {
			keys = append(keys, rediskeys.UserPointsSummary(productID, uid))
		}
	}
	_ = t.cache.DeleteDetached(ctx, 3*time.Second, keys...)
}
