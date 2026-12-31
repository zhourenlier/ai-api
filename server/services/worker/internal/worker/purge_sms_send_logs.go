package worker

import (
	"context"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	"project.com/pkg/observability"
)

const (
	defaultSMSSendLogsRetentionDays = 90
	smsSendLogsPurgeBatchPause      = 50 * time.Millisecond
)

// smsSendLogsPurgeTask 负责串行遍历已就绪产品子库，按 90 天保留期卸载过期 sms_send_logs 月度分区并分批清理 DEFAULT 残留行。
type smsSendLogsPurgeTask struct {
	products      *defaultdata.ProductProvider
	manager       *productdata.ProductDBManager
	location      *time.Location
	retentionDays int
	batchSize     int
	metrics       *observability.Metrics
	logger        *slog.Logger
}

// newSMSSendLogsPurgeTask 创建产品子库 sms_send_logs 分区卸载与兜底清理任务。
func newSMSSendLogsPurgeTask(
	products *defaultdata.ProductProvider,
	manager *productdata.ProductDBManager,
	location *time.Location,
	retentionDays int,
	batchSize int,
	metrics *observability.Metrics,
) *smsSendLogsPurgeTask {
	if location == nil {
		location = time.FixedZone("Asia/Shanghai", 8*3600)
	}
	if retentionDays <= 0 {
		retentionDays = defaultSMSSendLogsRetentionDays
	}
	if batchSize <= 0 {
		batchSize = 1000
	}
	return &smsSendLogsPurgeTask{
		products:      products,
		manager:       manager,
		location:      location,
		retentionDays: retentionDays,
		batchSize:     batchSize,
		metrics:       metrics,
		logger:        slog.Default(),
	}
}

// withLogger 绑定结构化日志记录器供清理任务输出逐库执行明细。
func (t *smsSendLogsPurgeTask) withLogger(logger *slog.Logger) *smsSendLogsPurgeTask {
	if logger != nil {
		t.logger = logger
	}
	return t
}

// Name 返回 sms_send_logs 清理任务在公共清理调度器中的稳定名称。
func (t *smsSendLogsPurgeTask) Name() string {
	return "sms_send_logs"
}

// Clean 串行遍历所有已就绪产品子库，先短事务卸载并删除过期整月分区，再分批删除 DEFAULT 分区超期残留行。
func (t *smsSendLogsPurgeTask) Clean(ctx context.Context) (int64, error) {
	cutoffTime := time.Now().In(t.location).AddDate(0, 0, -t.retentionDays)
	return forEachReadyProductDB(ctx, t.products, t.manager, t.logger, "sms_send_logs.purge.skip_product", func(prodCtx context.Context, prod readyProductItem) (int64, error) {
		droppedPartitions, dropErr := productdata.DropExpiredMonthlyPartitions(prodCtx, prod.DB.SQLDB(), productdata.TableSMSSendLogs, t.location, cutoffTime)
		if dropErr != nil {
			t.logger.Error("sms_send_logs.purge.drop_partitions_failed",
				"product_id", prod.ID,
				"product_key", prod.ProductKey,
				"dropped_partitions", droppedPartitions,
				"error", dropErr,
			)
		}
		deleted, batchErr := runBatchLoop(prodCtx, t.batchSize, smsSendLogsPurgeBatchPause, 0, func(batchCtx context.Context, limit int) (int64, error) {
			return prod.DB.SMSSendLogs().PurgeBeforeBatch(batchCtx, cutoffTime, limit)
		})
		if deleted > 0 {
			t.metrics.Add(observability.SMSSendLogsPurged, uint64(deleted))
		}
		if batchErr != nil {
			t.logger.Error("sms_send_logs.purge.batch_failed",
				"product_id", prod.ID,
				"product_key", prod.ProductKey,
				"deleted", deleted,
				"error", batchErr,
			)
			return deleted, batchErr
		}
		t.logger.Info("sms_send_logs.purge.product_finished",
			"product_id", prod.ID,
			"product_key", prod.ProductKey,
			"cutoff_time", cutoffTime.Format(time.RFC3339),
			"dropped_partitions", droppedPartitions,
			"rows_deleted", deleted,
		)
		return deleted + int64(len(droppedPartitions)), nil
	})
}
