package worker

import (
	"context"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
)

// pointExpirationPurgeTask 负责每日串行巡检所有已就绪产品子库，将到期临时/活动积分批次归零、写流水并失效用户缓存。
type pointExpirationPurgeTask struct {
	products  *defaultdata.ProductProvider
	manager   *productdata.ProductDBManager
	cache     *redisx.Cache
	batchSize int
	logger    *slog.Logger
}

// newPointExpirationPurgeTask 创建临时与活动积分到期账面归零定时任务实例。
func newPointExpirationPurgeTask(
	products *defaultdata.ProductProvider,
	manager *productdata.ProductDBManager,
	cache *redisx.Cache,
	batchSize int,
	logger *slog.Logger,
) *pointExpirationPurgeTask {
	if logger == nil {
		logger = slog.Default()
	}
	if batchSize <= 0 {
		batchSize = 200
	}
	return &pointExpirationPurgeTask{
		products:  products,
		manager:   manager,
		cache:     cache,
		batchSize: batchSize,
		logger:    logger,
	}
}

// Name 返回积分到期归零任务在公共串行清理调度器中的稳定名称。
func (t *pointExpirationPurgeTask) Name() string {
	return "point_expiration"
}

// Clean 遍历全部已就绪产品子库，分批将已过期的临时与活动积分余额归零并记录到期失效流水，返回处理批次总数。
func (t *pointExpirationPurgeTask) Clean(ctx context.Context) (int64, error) {
	now := time.Now().UTC()
	return forEachReadyProductDB(ctx, t.products, t.manager, t.logger, "point_expiration.skip_product", func(prodCtx context.Context, prod readyProductItem) (int64, error) {
		return t.expireProductBuckets(prodCtx, prod.DB, prod.ID, prod.ProductKey, now), nil
	})
}

// expireProductBuckets 在单个产品子库内循环分批事务归零到期积分批次，并在提交后失效受影响用户的积分汇总缓存。
func (t *pointExpirationPurgeTask) expireProductBuckets(ctx context.Context, db *productdata.ProductData, productID int, productKey string, now time.Time) int64 {
	total, err := runBatchLoop(ctx, t.batchSize, 0, 0, func(batchCtx context.Context, limit int) (int64, error) {
		var (
			affected      int64
			affectedUsers []int
		)
		txErr := db.WithTx(batchCtx, func(tx *productdata.ProductData) error {
			n, users, batchErr := tx.UserPoints().ExpireDueBucketsBatch(batchCtx, now, limit)
			affected = n
			affectedUsers = users
			return batchErr
		})
		if txErr != nil {
			return 0, txErr
		}
		t.invalidateExpiredUsersCache(batchCtx, productID, affectedUsers)
		return affected, nil
	})
	if err != nil && ctx.Err() == nil {
		t.logger.Error("point_expiration.batch_failed", "product_id", productID, "product_key", productKey, "error", err)
	}
	return total
}

// invalidateExpiredUsersCache 批量删除本批次到期归零用户的积分汇总 Redis 缓存。
func (t *pointExpirationPurgeTask) invalidateExpiredUsersCache(ctx context.Context, productID int, userIDs []int) {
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
