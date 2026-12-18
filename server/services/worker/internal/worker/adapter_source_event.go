package worker

import (
	"context"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/worker/consumer/handlers"
)

type productSourceEventStoreAdapter struct {
	products *defaultdata.ProductProvider
	manager  *productdata.ProductDBManager
	cache    *redisx.Cache
	logger   *slog.Logger
}

// RecordSourceEventIdempotent 在产品子库单事务内按「幂等 → 行锁累加 PV → 明细判重 → 写明细 → 新设备累加 UV」顺序原子落盘（不依赖 Redis 锁）。
func (a *productSourceEventStoreAdapter) RecordSourceEventIdempotent(ctx context.Context, input handlers.SourceEventRecordInput) (bool, int, error) {
	db, err := resolveReadyProductDB(ctx, a.products, a.manager, input.ProductID)
	if err != nil {
		return false, 0, err
	}
	sourceID, err := a.resolveSourceID(ctx, db, input.ProductID, input.SourceName)
	if err != nil {
		return false, 0, err
	}

	started := time.Now()
	var duplicate bool
	err = db.WithTx(ctx, func(txDB *productdata.ProductData) error {
		inserted, markErr := txDB.ProcessedMessages().MarkProcessed(ctx, input.Consumer, input.MessageID)
		if markErr != nil {
			return markErr
		}
		if !inserted {
			duplicate = true
			return nil
		}
		// 1. 先对当天汇总行执行 ON CONFLICT PV+1 并获取排他行锁，串行化同日同渠道同事件的 UV 判重。
		if incErr := txDB.SourceDailyStats().IncrementTotal(ctx, input.StatDate, sourceID, input.EventType, input.OccurredAt); incErr != nil {
			return incErr
		}
		// 2. 在已持有汇总行锁且 READ COMMITTED 可见最新已提交明细的前提下判重。
		existsToday, existErr := txDB.SourceEventLogs().ExistsInRange(ctx, sourceID, input.EventType, input.DeviceCode, input.DayStart, input.DayEnd)
		if existErr != nil {
			return existErr
		}
		// 3. 写入单条设备事件明细（含操作系统平台枚举 os）。
		if _, createErr := txDB.SourceEventLogs().Create(ctx, productdata.SourceEventLogCreateInput{
			SourceID:   sourceID,
			EventType:  input.EventType,
			Os:         input.Os,
			DeviceCode: input.DeviceCode,
			CreatedAt:  input.OccurredAt,
		}); createErr != nil {
			return createErr
		}
		// 4. 当日首次出现的设备直接累加 UV+1（行锁已持有，无额外等待）。
		if !existsToday {
			return txDB.SourceDailyStats().IncrementUnique(ctx, input.StatDate, sourceID, input.EventType, input.OccurredAt)
		}
		return nil
	})
	if err == nil && a.logger != nil {
		if durationMS := time.Since(started).Milliseconds(); durationMS >= 100 {
			a.logger.Warn("source_event.tx.slow",
				"product_id", input.ProductID,
				"source_id", sourceID,
				"event_type", input.EventType,
				"source_event_tx_duration_ms", durationMS,
			)
		}
	}
	return duplicate, sourceID, err
}

// resolveSourceID 经 Redis 缓存加载当前产品有效渠道白名单并复用领域规则归一；未命中缓存或缺少 default 时回源数据库。
func (a *productSourceEventStoreAdapter) resolveSourceID(ctx context.Context, db *productdata.ProductData, productID int, rawName string) (int, error) {
	sourceMap, err := a.loadSourceMap(ctx, db, productID)
	if err != nil {
		return 0, err
	}
	if id, ok := handlers.ResolveSourceIDFromMap(sourceMap, rawName); ok {
		return id, nil
	}
	def, err := db.Sources().EnsureDefault(ctx)
	if err != nil {
		return 0, err
	}
	if a.cache != nil {
		_ = a.cache.Delete(ctx, rediskeys.ProductSources(productID))
	}
	return def.ID, nil
}

// loadSourceMap 优先从 Redis 读取当前产品的全部有效渠道映射，缓存异常自动降级回源产品子库。
func (a *productSourceEventStoreAdapter) loadSourceMap(ctx context.Context, db *productdata.ProductData, productID int) (map[string]int, error) {
	if a.cache == nil {
		return db.Sources().ListAllMap(ctx)
	}
	loaded, found, err := redisx.GetOrLoad(ctx, a.cache, rediskeys.ProductSources(productID), redisx.CacheOptions{
		TTL: 60 * time.Second,
	}, func(loadCtx context.Context) (map[string]int, bool, error) {
		items, listErr := db.Sources().ListAllMap(loadCtx)
		if listErr != nil {
			return nil, false, listErr
		}
		return items, true, nil
	})
	if err != nil {
		return nil, err
	}
	if !found || loaded == nil {
		return map[string]int{}, nil
	}
	return loaded, nil
}
