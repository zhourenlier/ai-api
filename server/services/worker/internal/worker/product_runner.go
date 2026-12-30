package worker

import (
	"context"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	sharedmodel "project.com/model"
)

// readyProductItem 封装遍历产品子库任务所需的就绪产品元信息与复用连接。
type readyProductItem struct {
	ID         int
	ProductKey string
	QueueMode  string
	DB         *productdata.ProductData
}

// forEachReadyProductDB 串行遍历全部已迁移且处于 ready 状态的产品子库并累加受影响行数；单库不可用时跳过，skipEvent 为空则静默跳过不记日志。
func forEachReadyProductDB(
	ctx context.Context,
	products *defaultdata.ProductProvider,
	manager *productdata.ProductDBManager,
	logger *slog.Logger,
	skipEvent string,
	fn func(context.Context, readyProductItem) (int64, error),
) (int64, error) {
	if products == nil || manager == nil {
		return 0, nil
	}
	items, err := products.ListMigrated(ctx)
	if err != nil {
		return 0, err
	}
	var totalAffected int64
	for _, prod := range items {
		if ctx.Err() != nil {
			return totalAffected, ctx.Err()
		}
		if prod.Status != sharedmodel.ProductStatusReady {
			continue
		}
		db, openErr := manager.Get(ctx, prod.ID)
		if openErr != nil {
			if logger != nil && skipEvent != "" {
				logger.Warn(skipEvent, "product_id", prod.ID, "product_key", prod.ProductKey, "error", openErr)
			}
			continue
		}
		affected, runErr := fn(ctx, readyProductItem{
			ID:         prod.ID,
			ProductKey: prod.ProductKey,
			QueueMode:  prod.QueueMode,
			DB:         db,
		})
		totalAffected += affected
		if runErr != nil && ctx.Err() != nil {
			return totalAffected, ctx.Err()
		}
	}
	return totalAffected, nil
}

// runBatchLoop 按批次上限、最大轮数（<=0 表示不限轮数）与批间歇循环执行分批处理函数，直至本批不满或上下文取消。
func runBatchLoop(
	ctx context.Context,
	batchSize int,
	pause time.Duration,
	maxRounds int,
	fn func(context.Context, int) (int64, error),
) (int64, error) {
	var total int64
	for round := 0; maxRounds <= 0 || round < maxRounds; round++ {
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
		affected, err := fn(ctx, batchSize)
		total += affected
		if err != nil {
			return total, err
		}
		if affected < int64(batchSize) {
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
	return total, nil
}
