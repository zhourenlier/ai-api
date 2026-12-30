package worker

import (
	"context"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
)

// productLogPartitionsTask 负责串行遍历所有已建库且就绪的产品子库，提前预建 source_event_logs 与 user_operation_logs 的按月子分区。
type productLogPartitionsTask struct {
	products    *defaultdata.ProductProvider
	manager     *productdata.ProductDBManager
	location    *time.Location
	aheadMonths int
	logger      *slog.Logger
}

// newProductLogPartitionsTask 创建产品子库按月日志分区预建任务实例。
func newProductLogPartitionsTask(
	products *defaultdata.ProductProvider,
	manager *productdata.ProductDBManager,
	location *time.Location,
	aheadMonths int,
	logger *slog.Logger,
) *productLogPartitionsTask {
	if logger == nil {
		logger = slog.Default()
	}
	if location == nil {
		location = time.FixedZone("Asia/Shanghai", 8*3600)
	}
	if aheadMonths <= 0 {
		aheadMonths = productdata.DefaultPartitionAheadMonths
	}
	return &productLogPartitionsTask{
		products:    products,
		manager:     manager,
		location:    location,
		aheadMonths: aheadMonths,
		logger:      logger,
	}
}

// Name 返回按月分区预建任务在公共清理调度器中的稳定名称。
func (t *productLogPartitionsTask) Name() string {
	return "log_partitions"
}

// Clean 串行遍历所有已就绪产品子库，幂等创建当月与未来数月的按月子分区与 DEFAULT 兜底分区，返回本次新建分区总数。
func (t *productLogPartitionsTask) Clean(ctx context.Context) (int64, error) {
	now := time.Now().In(t.location)
	return forEachReadyProductDB(ctx, t.products, t.manager, t.logger, "log_partitions.ensure.skip_product", func(prodCtx context.Context, prod readyProductItem) (int64, error) {
		created, ensureErr := productdata.EnsureLogPartitions(prodCtx, prod.DB.SQLDB(), t.location, now, t.aheadMonths)
		if ensureErr != nil {
			t.logger.Error("log_partitions.ensure.product_failed", "product_id", prod.ID, "product_key", prod.ProductKey, "created", created, "error", ensureErr)
			return created, ensureErr
		}
		t.logger.Info("log_partitions.ensure.product_finished",
			"product_id", prod.ID,
			"product_key", prod.ProductKey,
			"ahead_months", t.aheadMonths,
			"partitions_created", created,
		)
		return created, nil
	})
}
