package worker

import (
	"context"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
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
	cutoffTime := time.Now().In(t.location).AddDate(0, 0, -t.retentionDays)
	cutoffDate := cutoffTime.Format("2006-01-02")

	return forEachReadyProductDB(ctx, t.products, t.manager, t.logger, "source_analytics.purge.skip_product", func(prodCtx context.Context, prod readyProductItem) (int64, error) {
		droppedPartitions, dropErr := productdata.DropExpiredMonthlyPartitions(prodCtx, prod.DB.SQLDB(), productdata.TableSourceEventLogs, t.location, cutoffTime)
		if dropErr != nil {
			t.logger.Error("source_analytics.purge.drop_partitions_failed", "product_id", prod.ID, "dropped_partitions", droppedPartitions, "error", dropErr)
		}
		logDeleted, logErr := runBatchLoop(prodCtx, t.batchSize, sourceAnalyticsPurgeBatchPause, 0, func(batchCtx context.Context, limit int) (int64, error) {
			return prod.DB.SourceEventLogs().PurgeBeforeBatch(batchCtx, cutoffTime, limit)
		})
		if logErr != nil {
			t.logger.Error("source_analytics.purge.logs_failed", "product_id", prod.ID, "deleted", logDeleted, "error", logErr)
			return logDeleted, logErr
		}
		statDeleted, statErr := runBatchLoop(prodCtx, t.batchSize, sourceAnalyticsPurgeBatchPause, 0, func(batchCtx context.Context, limit int) (int64, error) {
			return prod.DB.SourceDailyStats().PurgeBeforeBatch(batchCtx, cutoffDate, limit)
		})
		if statErr != nil {
			t.logger.Error("source_analytics.purge.stats_failed", "product_id", prod.ID, "deleted", statDeleted, "error", statErr)
			return logDeleted + statDeleted, statErr
		}
		t.logger.Info("source_analytics.purge.product_finished",
			"product_id", prod.ID,
			"product_key", prod.ProductKey,
			"cutoff_date", cutoffDate,
			"dropped_partitions", droppedPartitions,
			"event_logs_deleted", logDeleted,
			"daily_stats_deleted", statDeleted,
		)
		return logDeleted + statDeleted, nil
	})
}
