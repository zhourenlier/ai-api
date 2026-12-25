package worker

import (
	"context"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	sharedmodel "project.com/model"
)

const (
	// sourceAnalyticsRetentionMonths 固定推广事件明细表与每日汇总表的历史数据保留期为 3 个月。
	sourceAnalyticsRetentionMonths = 3
	// sourceAnalyticsPurgeBatchSize 控制单次子查询删除行数上限，避免长事务锁表。
	sourceAnalyticsPurgeBatchSize = 1000
	// sourceAnalyticsPurgeBatchPause 控制每批删除间的短暂休眠以平滑数据库 I/O。
	sourceAnalyticsPurgeBatchPause = 50 * time.Millisecond
)

// productAnalyticsPurgeTask 负责串行遍历所有已建库且就绪的产品子库，清理超过保留期的 source_event_logs 与 source_daily_stats。
type productAnalyticsPurgeTask struct {
	products      *defaultdata.ProductProvider
	manager       *productdata.ProductDBManager
	location      *time.Location
	retentionDays int
	batchSize     int
	logger        *slog.Logger
}

// newProductAnalyticsPurgeTask 创建产品子库推广事件明细与日汇总保留期清理任务。
func newProductAnalyticsPurgeTask(
	products *defaultdata.ProductProvider,
	manager *productdata.ProductDBManager,
	location *time.Location,
	retentionDays int,
	batchSize int,
	logger *slog.Logger,
) *productAnalyticsPurgeTask {
	if logger == nil {
		logger = slog.Default()
	}
	if location == nil {
		location = time.FixedZone("Asia/Shanghai", 8*3600)
	}
	if retentionDays <= 0 {
		retentionDays = 90
	}
	if batchSize <= 0 {
		batchSize = sourceAnalyticsPurgeBatchSize
	}
	return &productAnalyticsPurgeTask{
		products:      products,
		manager:       manager,
		location:      location,
		retentionDays: retentionDays,
		batchSize:     batchSize,
		logger:        logger,
	}
}

// Name 返回该清理任务在公共清理服务中的稳定名称。
func (t *productAnalyticsPurgeTask) Name() string {
	return "source_analytics"
}

// Clean 串行遍历所有已就绪产品子库，依次分批清理超过 3 个月的 source_event_logs 与 source_daily_stats。
func (t *productAnalyticsPurgeTask) Clean(ctx context.Context) (int64, error) {
	items, err := t.products.ListMigrated(ctx)
	if err != nil {
		return 0, err
	}
	cutoffTime := time.Now().In(t.location).AddDate(0, 0, -t.retentionDays)
	cutoffDate := cutoffTime.Format("2006-01-02")

	var totalDeleted int64
	for _, prod := range items {
		if ctx.Err() != nil {
			return totalDeleted, ctx.Err()
		}
		if prod.Status != sharedmodel.ProductStatusReady {
			continue
		}
		db, openErr := t.manager.Get(ctx, prod.ID)
		if openErr != nil {
			t.logger.Warn("source_analytics.purge.skip_product", "product_id", prod.ID, "product_key", prod.ProductKey, "error", openErr)
			continue
		}
		droppedPartitions, dropErr := productdata.DropExpiredMonthlyPartitions(ctx, db.SQLDB(), productdata.TableSourceEventLogs, t.location, cutoffTime)
		if dropErr != nil {
			t.logger.Error("source_analytics.purge.drop_partitions_failed", "product_id", prod.ID, "dropped_partitions", droppedPartitions, "error", dropErr)
		}
		logDeleted, logErr := purgeInBatches(ctx, t.batchSize, sourceAnalyticsPurgeBatchPause, func(batchCtx context.Context, limit int) (int64, error) {
			return db.SourceEventLogs().PurgeBeforeBatch(batchCtx, cutoffTime, limit)
		})
		totalDeleted += logDeleted
		if logErr != nil {
			t.logger.Error("source_analytics.purge.logs_failed", "product_id", prod.ID, "deleted", logDeleted, "error", logErr)
			continue
		}
		statDeleted, statErr := purgeInBatches(ctx, t.batchSize, sourceAnalyticsPurgeBatchPause, func(batchCtx context.Context, limit int) (int64, error) {
			return db.SourceDailyStats().PurgeBeforeBatch(batchCtx, cutoffDate, limit)
		})
		totalDeleted += statDeleted
		if statErr != nil {
			t.logger.Error("source_analytics.purge.stats_failed", "product_id", prod.ID, "deleted", statDeleted, "error", statErr)
			continue
		}
		t.logger.Info("source_analytics.purge.product_finished",
			"product_id", prod.ID,
			"product_key", prod.ProductKey,
			"cutoff_date", cutoffDate,
			"dropped_partitions", droppedPartitions,
			"event_logs_deleted", logDeleted,
			"daily_stats_deleted", statDeleted,
		)
	}
	return totalDeleted, nil
}

// purgeInBatches 按批次上限与批间歇循环执行单表删除函数，直至本表过期数据清空或上下文取消。
func purgeInBatches(ctx context.Context, batchSize int, pause time.Duration, fn func(context.Context, int) (int64, error)) (int64, error) {
	var total int64
	for {
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
		deleted, err := fn(ctx, batchSize)
		if err != nil {
			return total, err
		}
		total += deleted
		if deleted < int64(batchSize) {
			return total, nil
		}
		if pause > 0 {
			timer := time.NewTimer(pause)
			select {
			case <-ctx.Done():
				timer.Stop()
				return total, ctx.Err()
			case <-timer.C:
			}
		}
	}
}
