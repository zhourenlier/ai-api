package worker

import (
	"context"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
)

const (
	defaultProcessedMessagesRetentionDays = 30
	processedMessagesPurgeBatchSize       = 1000
	processedMessagesPurgeBatchPause      = 50 * time.Millisecond
)

// processedMessagesPurgeInput 封装双库消费幂等表清理任务所需的配置与数据源依赖。
type processedMessagesPurgeInput struct {
	MasterProcessed *defaultdata.ProcessedMessageProvider
	Products        *defaultdata.ProductProvider
	Manager         *productdata.ProductDBManager
	Location        *time.Location
	RetentionDays   int
	BatchSize       int
	Logger          *slog.Logger
}

// processedMessagesPurgeTask 负责定期分批清理主库及全部已就绪产品子库中超过保留期（默认 30 天）的 MQ 消费幂等记录。
type processedMessagesPurgeTask struct {
	masterProcessed *defaultdata.ProcessedMessageProvider
	products        *defaultdata.ProductProvider
	manager         *productdata.ProductDBManager
	location        *time.Location
	retentionDays   int
	batchSize       int
	logger          *slog.Logger
}

// newProcessedMessagesPurgeTask 创建覆盖主库与产品子库的消费幂等记录定时清理任务实例。
func newProcessedMessagesPurgeTask(input processedMessagesPurgeInput) *processedMessagesPurgeTask {
	logger := input.Logger
	if logger == nil {
		logger = slog.Default()
	}
	loc := input.Location
	if loc == nil {
		loc = time.FixedZone("Asia/Shanghai", 8*3600)
	}
	retention := input.RetentionDays
	if retention <= 0 {
		retention = defaultProcessedMessagesRetentionDays
	}
	batchSize := input.BatchSize
	if batchSize <= 0 {
		batchSize = processedMessagesPurgeBatchSize
	}
	return &processedMessagesPurgeTask{
		masterProcessed: input.MasterProcessed,
		products:        input.Products,
		manager:         input.Manager,
		location:        loc,
		retentionDays:   retention,
		batchSize:       batchSize,
		logger:          logger,
	}
}

// Name 返回双库消费幂等记录清理任务在公共串行清理调度器中的稳定名称。
func (t *processedMessagesPurgeTask) Name() string {
	return "processed_messages"
}

// Clean 先分批清理主库过期消费幂等记录，再串行遍历所有已就绪产品子库执行分批清理，返回累计删除总行数。
func (t *processedMessagesPurgeTask) Clean(ctx context.Context) (int64, error) {
	cutoff := time.Now().In(t.location).AddDate(0, 0, -t.retentionDays)
	var totalDeleted int64

	if t.masterProcessed != nil {
		masterDeleted, err := runBatchLoop(ctx, t.batchSize, processedMessagesPurgeBatchPause, 0, func(batchCtx context.Context, limit int) (int64, error) {
			return t.masterProcessed.PurgeBefore(batchCtx, cutoff, limit)
		})
		totalDeleted += masterDeleted
		if err != nil {
			t.logger.Warn("purge master processed_messages interrupted", "deleted", masterDeleted, "error", err)
			return totalDeleted, err
		}
	}

	prodDeleted, err := forEachReadyProductDB(ctx, t.products, t.manager, t.logger, "skip processed_messages purge for unavailable product", func(prodCtx context.Context, prod readyProductItem) (int64, error) {
		deleted, purgeErr := runBatchLoop(prodCtx, t.batchSize, processedMessagesPurgeBatchPause, 0, func(batchCtx context.Context, limit int) (int64, error) {
			return prod.DB.ProcessedMessages().PurgeBefore(batchCtx, cutoff, limit)
		})
		if purgeErr != nil {
			t.logger.Warn("purge product processed_messages interrupted", "product_id", prod.ID, "product_key", prod.ProductKey, "deleted", deleted, "error", purgeErr)
		}
		return deleted, purgeErr
	})
	return totalDeleted + prodDeleted, err
}
