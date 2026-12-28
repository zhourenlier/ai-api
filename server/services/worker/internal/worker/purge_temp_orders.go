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
	tempOrdersPurgeBatchSize  = 500
	tempOrdersPurgeBatchPause = 50 * time.Millisecond
)

// tempOrdersPurgeTask 负责串行遍历所有就绪产品子库，自动清理满 3 天未支付的临时订单，并同事务将绑定优惠券置为失效（绝不回退）。
type tempOrdersPurgeTask struct {
	products  *defaultdata.ProductProvider
	manager   *productdata.ProductDBManager
	batchSize int
	logger    *slog.Logger
}

// newTempOrdersPurgeTask 创建产品子库 3 天未支付临时订单清理任务。
func newTempOrdersPurgeTask(
	products *defaultdata.ProductProvider,
	manager *productdata.ProductDBManager,
	batchSize int,
	logger *slog.Logger,
) *tempOrdersPurgeTask {
	if logger == nil {
		logger = slog.Default()
	}
	if batchSize <= 0 {
		batchSize = tempOrdersPurgeBatchSize
	}
	return &tempOrdersPurgeTask{
		products:  products,
		manager:   manager,
		batchSize: batchSize,
		logger:    logger,
	}
}

// Name 返回该清理任务在公共清理服务中的稳定名称（支持 -run-once=housekeeping:temp_orders）。
func (t *tempOrdersPurgeTask) Name() string {
	return "temp_orders"
}

// Clean 遍历全部就绪产品子库，分批删除已过 3 天有效期的未支付临时订单并同步作废关联优惠券（order_extras 零孤儿）。
func (t *tempOrdersPurgeTask) Clean(ctx context.Context) (int64, error) {
	items, err := t.products.ListMigrated(ctx)
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC()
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
			t.logger.Warn("skip temp orders purge for unavailable product", "product_id", prod.ID, "product_key", prod.ProductKey, "error", openErr)
			continue
		}
		deleted, purgeErr := t.purgeProductTempOrders(ctx, db, now)
		totalDeleted += deleted
		if purgeErr != nil {
			t.logger.Warn("purge product temp orders interrupted", "product_id", prod.ID, "product_key", prod.ProductKey, "deleted", deleted, "error", purgeErr)
		}
	}
	return totalDeleted, nil
}

// purgeProductTempOrders 对单个产品子库循环分批锁定过期临时单，先置绑券失效再物理删除 temp_orders。
func (t *tempOrdersPurgeTask) purgeProductTempOrders(ctx context.Context, db *productdata.ProductData, now time.Time) (int64, error) {
	var total int64
	for {
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
		var batchDeleted int
		err := db.WithTx(ctx, func(tx *productdata.ProductData) error {
			batch, lockErr := tx.TempOrders().LockExpiredBatch(ctx, now, t.batchSize)
			if lockErr != nil {
				return lockErr
			}
			if len(batch) == 0 {
				return nil
			}
			tempIDs := make([]int, 0, len(batch))
			couponIDs := make([]int, 0, len(batch))
			for _, item := range batch {
				tempIDs = append(tempIDs, item.ID)
				if item.UserCouponID > 0 {
					couponIDs = append(couponIDs, item.UserCouponID)
				}
			}
			if len(couponIDs) > 0 {
				if _, invErr := tx.UserCoupons().InvalidateByIDs(ctx, couponIDs, now); invErr != nil {
					return invErr
				}
			}
			deleted, delErr := tx.TempOrders().DeleteByIDs(ctx, tempIDs)
			if delErr != nil {
				return delErr
			}
			batchDeleted = deleted
			return nil
		})
		if err != nil {
			return total, err
		}
		total += int64(batchDeleted)
		if batchDeleted < t.batchSize {
			return total, nil
		}
		select {
		case <-ctx.Done():
			return total, ctx.Err()
		case <-time.After(tempOrdersPurgeBatchPause):
		}
	}
}
