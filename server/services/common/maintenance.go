package common

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/sync/singleflight"
	"project.com/pkg/httpx"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
)

// MaintenanceInfo 描述单个产品当前生效中的维护公告信息。
type MaintenanceInfo struct {
	Title   string     `json:"title"`
	Content string     `json:"content"`
	StartAt *time.Time `json:"startAt"`
	EndAt   *time.Time `json:"endAt"`
}

// MaintenanceLookup 定义按整数产品 ID 查询生效维护通知的窄接口，保持 services/common 零 Ent 依赖。
type MaintenanceLookup interface {
	LookupActiveMaintenance(ctx context.Context, productID int) (*MaintenanceInfo, error)
}

type cachedMaintenance struct {
	info      *MaintenanceInfo
	expiresAt time.Time
}

// ProductMaintenanceMiddleware 负责在连接产品子库之前拦截开启维护的单个产品请求并返回 503 SERVICE_MAINTENANCE。
type ProductMaintenanceMiddleware struct {
	lookup     MaintenanceLookup
	redisCache *redisx.Cache
	ttl        time.Duration
	mu         sync.RWMutex
	cache      map[int]cachedMaintenance
	sfGroup    singleflight.Group
}

// NewProductMaintenanceMiddleware 创建带本地 3 秒回退缓存的单产品维护拦截中间件。
func NewProductMaintenanceMiddleware(lookup MaintenanceLookup) *ProductMaintenanceMiddleware {
	return &ProductMaintenanceMiddleware{
		lookup: lookup,
		ttl:    3 * time.Second,
		cache:  make(map[int]cachedMaintenance),
	}
}

// NewCachedProductMaintenance 创建挂载 Redis 共享缓存的单产品维护通知拦截中间件，供 Wire 统一装配使用。
func NewCachedProductMaintenance(lookup MaintenanceLookup, cache *redisx.Cache) *ProductMaintenanceMiddleware {
	return NewProductMaintenanceMiddleware(lookup).SetCache(cache)
}

// SetCache 注入 Redis 共享缓存以启用跨实例维护状态缓存（维护中 30s、非维护空值 5s，支持写后主动失效）。
func (m *ProductMaintenanceMiddleware) SetCache(cache *redisx.Cache) *ProductMaintenanceMiddleware {
	m.redisCache = cache
	return m
}

// Handler 返回标准 Gin 中间件；必须挂载在 ResolveProduct 之后，仅拦截当前开启维护的产品请求。
func (m *ProductMaintenanceMiddleware) Handler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		prod, ok := GetProductContext(ctx)
		if !ok || prod.ID <= 0 {
			httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
			ctx.Abort()
			return
		}
		info, err := m.getActive(ctx.Request.Context(), prod.ID)
		if err != nil {
			httpx.Failure(ctx, http.StatusInternalServerError, "INTERNAL_ERROR", "服务暂时不可用")
			ctx.Abort()
			return
		}
		if info != nil {
			if info.EndAt != nil {
				if remaining := time.Until(*info.EndAt); remaining > 0 {
					ctx.Header("Retry-After", strconv.Itoa(int(math.Ceil(remaining.Seconds()))))
				}
			}
			message := info.Content
			if message == "" {
				message = info.Title
			}
			if message == "" {
				message = "当前产品正在维护中，请稍后再试"
			}
			httpx.FailureWithData(ctx, http.StatusServiceUnavailable, "SERVICE_MAINTENANCE", message, info)
			ctx.Abort()
			return
		}
		ctx.Next()
	}
}

// getActive 按整数 productID 优先经 Redis 共享缓存读取生效维护通知；未配置 Redis 时回退本地 3 秒缓存。
func (m *ProductMaintenanceMiddleware) getActive(ctx context.Context, productID int) (*MaintenanceInfo, error) {
	if m.lookup == nil {
		return nil, nil
	}
	if m.redisCache != nil {
		info, found, err := redisx.GetOrLoad(ctx, m.redisCache, rediskeys.ActiveMaintenance(productID), redisx.CacheOptions{
			TTL:     30 * time.Second,
			NullTTL: 5 * time.Second,
		}, func(loadCtx context.Context) (MaintenanceInfo, bool, error) {
			active, lookupErr := m.lookup.LookupActiveMaintenance(loadCtx, productID)
			if lookupErr != nil {
				return MaintenanceInfo{}, false, lookupErr
			}
			if active == nil {
				return MaintenanceInfo{}, false, nil
			}
			return *active, true, nil
		})
		if err != nil || !found {
			return nil, err
		}
		return &info, nil
	}
	now := time.Now()
	m.mu.RLock()
	if item, ok := m.cache[productID]; ok && now.Before(item.expiresAt) {
		m.mu.RUnlock()
		return item.info, nil
	}
	m.mu.RUnlock()

	key := strconv.Itoa(productID)
	val, err, _ := m.sfGroup.Do(key, func() (any, error) {
		info, lookupErr := m.lookup.LookupActiveMaintenance(ctx, productID)
		if lookupErr != nil {
			return nil, lookupErr
		}
		entry := cachedMaintenance{info: info, expiresAt: time.Now().Add(m.ttl)}
		m.mu.Lock()
		m.cache[productID] = entry
		m.mu.Unlock()
		return entry, nil
	})
	if err != nil {
		return nil, err
	}
	return val.(cachedMaintenance).info, nil
}
