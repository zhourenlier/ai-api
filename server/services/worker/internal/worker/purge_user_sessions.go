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
	defaultUserSessionsRetentionDays = 180
	userSessionsPurgeBatchSize       = 1000
	userSessionsPurgeBatchPause      = 50 * time.Millisecond
)

// userSessionsPurgeTask 负责串行遍历所有已建库且就绪的产品子库，分批清理超过保留期的已吊销或已过期用户会话。
type userSessionsPurgeTask struct {
	products      *defaultdata.ProductProvider
	manager       *productdata.ProductDBManager
	location      *time.Location
	retentionDays int
	batchSize     int
	logger        *slog.Logger
}

// newUserSessionsPurgeTask 创建产品子库历史用户会话保留期清理任务。
func newUserSessionsPurgeTask(
	products *defaultdata.ProductProvider,
	manager *productdata.ProductDBManager,
	location *time.Location,
	retentionDays int,
	batchSize int,
	logger *slog.Logger,
) *userSessionsPurgeTask {
	if logger == nil {
		logger = slog.Default()
	}
	if location == nil {
		location = time.FixedZone("Asia/Shanghai", 8*3600)
	}
	if retentionDays <= 0 {
		retentionDays = defaultUserSessionsRetentionDays
	}
	if batchSize <= 0 {
		batchSize = userSessionsPurgeBatchSize
	}
	return &userSessionsPurgeTask{
		products:      products,
		manager:       manager,
		location:      location,
		retentionDays: retentionDays,
		batchSize:     batchSize,
		logger:        logger,
	}
}

// Name 返回该清理任务在公共清理服务中的稳定名称。
func (t *userSessionsPurgeTask) Name() string {
	return "user_sessions"
}

// Clean 串行遍历所有已就绪产品子库，分批删除超过保留期的已吊销或已过期会话记录（绝不删除在线会话）。
func (t *userSessionsPurgeTask) Clean(ctx context.Context) (int64, error) {
	items, err := t.products.ListMigrated(ctx)
	if err != nil {
		return 0, err
	}
	cutoff := time.Now().In(t.location).AddDate(0, 0, -t.retentionDays)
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
			t.logger.Warn("skip user sessions purge for unavailable product", "product_id", prod.ID, "product_key", prod.ProductKey, "error", openErr)
			continue
		}
		deleted, purgeErr := t.purgeProductSessions(ctx, db, cutoff)
		totalDeleted += deleted
		if purgeErr != nil {
			t.logger.Warn("purge product user sessions interrupted", "product_id", prod.ID, "product_key", prod.ProductKey, "deleted", deleted, "error", purgeErr)
		}
	}
	return totalDeleted, nil
}

// purgeProductSessions 对单个产品子库循环分批删除过期历史会话并在批次间短暂休眠以平滑 I/O。
func (t *userSessionsPurgeTask) purgeProductSessions(ctx context.Context, db *productdata.ProductData, cutoff time.Time) (int64, error) {
	var total int64
	for {
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
		deleted, err := db.UserSessions().PurgeExpiredBefore(ctx, cutoff, t.batchSize)
		total += deleted
		if err != nil {
			return total, err
		}
		if deleted < int64(t.batchSize) {
			return total, nil
		}
		select {
		case <-ctx.Done():
			return total, ctx.Err()
		case <-time.After(userSessionsPurgeBatchPause):
		}
	}
}
