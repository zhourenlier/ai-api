package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	pointdata "project.com/data/product/point"
	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/worker/consumer"
	"project.com/services/worker/consumer/handlers"
)

const pointsSettingCacheTTL = 5 * time.Minute

// productPointOperationStoreAdapter 将产品子库积分账本引擎适配为 Worker 消费者窄接口。
type productPointOperationStoreAdapter struct {
	products *defaultdata.ProductProvider
	manager  *productdata.ProductDBManager
	cache    *redisx.Cache
	metrics  *observability.Metrics
	logger   *slog.Logger
}

// ExecutePointOperationIdempotent 在目标产品子库单一事务内幂等执行积分操作单（扣减/回退/发放）并清理用户积分缓存。
func (a *productPointOperationStoreAdapter) ExecutePointOperationIdempotent(
	ctx context.Context,
	productID int,
	consumerName, messageID string,
	payload messaging.PointsOperationPayload,
) (handlers.PointOperationExecResult, error) {
	db, err := resolveReadyProductDB(ctx, a.products, a.manager, productID)
	if err != nil {
		return handlers.PointOperationExecResult{}, err
	}
	now := time.Now().UTC()
	var result handlers.PointOperationExecResult
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		inserted, procErr := tx.ProcessedMessages().MarkProcessed(ctx, consumerName, messageID)
		if procErr != nil {
			return procErr
		}
		if !inserted {
			result.Duplicate = true
			return nil
		}
		loadSetting := func(loadCtx context.Context) (sharedmodel.PointsSetting, error) {
			return a.loadPointsSetting(loadCtx, productID, tx)
		}
		execRes, execErr := tx.ExecutePointOpTx(ctx, payload.OpID, loadSetting, now)
		if execErr != nil {
			return execErr
		}
		result.AlreadyDone = execRes.AlreadyDone
		if execRes.Op != nil {
			result.Status = execRes.Op.Status
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, pointdata.ErrInvalidPointOp) {
			return handlers.PointOperationExecResult{}, consumer.Permanent(err)
		}
		return handlers.PointOperationExecResult{}, err
	}
	if !result.Duplicate && !result.AlreadyDone {
		a.invalidateUserPointsCache(ctx, productID, payload.UserID)
		if result.Status == sharedmodel.PointOpStatusSucceeded {
			a.metrics.Increment(observability.PointOpsSucceeded)
		} else if result.Status == sharedmodel.PointOpStatusFailed {
			a.metrics.Increment(observability.PointOpsFailed)
		}
	}
	return result, nil
}

// loadPointsSetting 优先读取 Redis 缓存的活动积分配置，未命中或异常时自动降级回源产品子库。
func (a *productPointOperationStoreAdapter) loadPointsSetting(
	ctx context.Context,
	productID int,
	tx *productdata.ProductData,
) (sharedmodel.PointsSetting, error) {
	loaded, _, err := redisx.GetOrLoad(ctx, a.cache, rediskeys.PointsSetting(productID), redisx.CacheOptions{
		TTL: pointsSettingCacheTTL,
	}, func(loadCtx context.Context) (sharedmodel.PointsSetting, bool, error) {
		setting, getErr := tx.Settings().GetPoints(loadCtx)
		if getErr != nil {
			return sharedmodel.PointsSetting{}, false, getErr
		}
		return setting, true, nil
	})
	if err != nil {
		return sharedmodel.PointsSetting{}, err
	}
	return sharedmodel.NormalizePointsSetting(loaded), nil
}

// invalidateUserPointsCache 在积分落账完成后以短超时上下文主动删除用户积分汇总缓存，避免旧值脏读。
func (a *productPointOperationStoreAdapter) invalidateUserPointsCache(ctx context.Context, productID, userID int) {
	if a.cache == nil || userID <= 0 {
		return
	}
	if err := a.cache.DeleteDetached(ctx, 2*time.Second, rediskeys.UserPointsSummary(productID, userID)); err != nil && a.logger != nil {
		a.logger.Warn("invalidate user points summary cache failed", "product_id", productID, "user_id", userID, "error", err)
	}
}
