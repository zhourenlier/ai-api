package worker

import (
	"context"
	"errors"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/worker/consumer/handlers"
)

type productStateStoreAdapter struct {
	products *defaultdata.ProductProvider
	cache    *redisx.Cache
}

// GetProduct 从主库读取产品建库状态并映射为 handlers 领域快照。
func (a *productStateStoreAdapter) GetProduct(ctx context.Context, productID int) (handlers.ProductProvisionState, error) {
	item, err := a.products.GetByID(ctx, productID)
	if err != nil {
		if defaultdata.IsNotFound(err) {
			return handlers.ProductProvisionState{}, handlers.ErrProvisionTargetNotFound
		}
		return handlers.ProductProvisionState{}, err
	}
	return handlers.ProductProvisionState{
		ID:             item.ID,
		ProductKey:     item.ProductKey,
		DBName:         item.DbName,
		Status:         item.Status,
		SchemaVersion:  item.SchemaVersion,
		LastMigratedAt: item.LastMigratedAt,
	}, nil
}

// MarkProvisioning 将主库产品状态条件更新为 provisioning 并递增尝试次数。
func (a *productStateStoreAdapter) MarkProvisioning(ctx context.Context, productID int) (bool, error) {
	return a.products.MarkProvisioning(ctx, productID)
}

// MarkReady 在建库和迁移完成后将主库产品状态回写为 ready，并主动失效 Redis 产品元数据缓存。
func (a *productStateStoreAdapter) MarkReady(ctx context.Context, productID int, schemaVersion string, migratedAt time.Time) error {
	if err := a.products.MarkReady(ctx, productID, schemaVersion, migratedAt); err != nil {
		return err
	}
	a.invalidateProductCache(ctx, productID)
	return nil
}

// MarkFailed 在建库失败时将主库产品状态回写为 failed，并主动失效 Redis 产品元数据缓存。
func (a *productStateStoreAdapter) MarkFailed(ctx context.Context, productID int, lastError string) error {
	if err := a.products.MarkFailed(ctx, productID, lastError); err != nil {
		return err
	}
	a.invalidateProductCache(ctx, productID)
	return nil
}

// invalidateProductCache 在建库状态变化后同步删除 Redis 中的产品 ID 与 Key 缓存，确保客户端即时生效。
func (a *productStateStoreAdapter) invalidateProductCache(ctx context.Context, productID int) {
	if a.cache == nil {
		return
	}
	keys := []string{rediskeys.ProductByID(productID)}
	if item, err := a.products.GetByID(ctx, productID); err == nil {
		keys = append(keys, rediskeys.ProductByKey(item.ProductKey))
	}
	_ = a.cache.Delete(ctx, keys...)
}

type provisionerAdapter struct {
	inner  *productdata.Provisioner
	locker *redisx.Locker
}

// WithLock 先抢占 Redis 分布式锁（带看门狗自动续期），再叠加 PostgreSQL 咨询锁确保多节点建库绝对互斥。
func (a *provisionerAdapter) WithLock(ctx context.Context, productKey string, fn func(context.Context) error) error {
	runDBLock := func(lockCtx context.Context) error {
		err := a.inner.WithLock(lockCtx, productKey, fn)
		if errors.Is(err, productdata.ErrProvisionLockBusy) {
			return handlers.ErrProvisionLockUnavailable
		}
		if errors.Is(err, productdata.ErrInvalidProvisionTarget) {
			return handlers.ErrProvisionInvalidTarget
		}
		return err
	}
	if a.locker == nil {
		return runDBLock(ctx)
	}
	err := a.locker.WithLock(ctx, rediskeys.LockProductWorkerProvision(productKey), redisx.LockOptions{
		TTL:       30 * time.Second,
		AutoRenew: true,
	}, runDBLock)
	if errors.Is(err, redisx.ErrLockNotAcquired) {
		return handlers.ErrProvisionLockUnavailable
	}
	return err
}

// Provision 代理受控建库与公共表结构迁移，并转换防建空库与非法目标错误。
func (a *provisionerAdapter) Provision(ctx context.Context, productKey, dbName string, allowCreateDB bool) (string, error) {
	version, err := a.inner.Provision(ctx, productKey, dbName, allowCreateDB)
	if err != nil {
		if errors.Is(err, productdata.ErrProductDatabaseMissing) {
			return "", handlers.ErrProvisionDatabaseMissing
		}
		if errors.Is(err, productdata.ErrInvalidProvisionTarget) {
			return "", handlers.ErrProvisionInvalidTarget
		}
		return "", err
	}
	return version, nil
}
