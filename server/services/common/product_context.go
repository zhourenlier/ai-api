package common

import (
	"container/list"
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/sync/singleflight"
	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/httpx"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
)

const (
	// ProductKeyHeader 是外部请求传递产品唯一标识的标准 HTTP Header 名称。
	ProductKeyHeader = "X-Product-Key"
	// ProductContextKey 是在 Gin 上下文中保存解析后产品上下文的键名。
	ProductContextKey = "product_context"
	// defaultMaxLocalProductCache 是未配置 Redis 时本地兜底缓存的最大条目数，防止随机不存在 Key 导致内存无限增长。
	defaultMaxLocalProductCache = 1024
)

// ErrProductNotFound 表示按 X-Product-Key 未在主库查到对应产品。
var ErrProductNotFound = errors.New("product not found")

// ProductContext 保存经过 ResolveProduct 校验后的产品基础信息，后续服务内部一律使用整数 ID。
type ProductContext struct {
	ID        int
	Key       string
	DBName    string
	QueueMode string
	Status    int
}

// ProductLookup 定义按产品标识查询主库产品元数据的窄接口，保持 services/common 零 Ent 依赖。
type ProductLookup interface {
	LookupProductByKey(ctx context.Context, productKey string) (ProductContext, error)
}

type cachedProduct struct {
	key       string
	ctx       ProductContext
	found     bool
	expiresAt time.Time
	element   *list.Element
}

// ProductResolverMiddleware 负责校验 X-Product-Key、经 Redis 共享缓存或有界本地 LRU 缓存解析产品并写入上下文。
type ProductResolverMiddleware struct {
	lookup        ProductLookup
	redisCache    *redisx.Cache
	ttl           time.Duration
	maxLocalCache int
	mu            sync.Mutex
	cache         map[string]*cachedProduct
	lru           *list.List
	sfGroup       singleflight.Group
}

// NewProductResolverMiddleware 创建带默认有界本地 LRU 回退缓存的独立产品解析中间件。
func NewProductResolverMiddleware(lookup ProductLookup) *ProductResolverMiddleware {
	return &ProductResolverMiddleware{
		lookup:        lookup,
		ttl:           30 * time.Second,
		maxLocalCache: defaultMaxLocalProductCache,
		cache:         make(map[string]*cachedProduct),
		lru:           list.New(),
	}
}

// NewCachedProductResolver 创建挂载 Redis 共享缓存的独立产品解析中间件，供 Wire 统一装配使用。
func NewCachedProductResolver(lookup ProductLookup, cache *redisx.Cache) *ProductResolverMiddleware {
	return NewProductResolverMiddleware(lookup).SetCache(cache)
}

// SetCache 注入 Redis 共享缓存以启用跨实例产品元数据缓存（TTL 60s，空值 10s）。
func (m *ProductResolverMiddleware) SetCache(cache *redisx.Cache) *ProductResolverMiddleware {
	m.redisCache = cache
	return m
}

// SetMaxLocalCache 设置未启用 Redis 时本地兜底缓存的最大容量上限；非正值时回退默认上限。
func (m *ProductResolverMiddleware) SetMaxLocalCache(limit int) *ProductResolverMiddleware {
	if limit <= 0 {
		limit = defaultMaxLocalProductCache
	}
	m.mu.Lock()
	m.maxLocalCache = limit
	m.evictOverflowLocked(time.Now())
	m.mu.Unlock()
	return m
}

// LocalCacheCount 返回当前本地回退缓存中的条目数，供监控与测试断言使用。
func (m *ProductResolverMiddleware) LocalCacheCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.cache)
}

// Handler 返回标准 Gin 中间件，强制校验 X-Product-Key 存在、格式合法且产品处于 ready 状态。
func (m *ProductResolverMiddleware) Handler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		key := strings.TrimSpace(ctx.GetHeader(ProductKeyHeader))
		if key == "" {
			httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
			ctx.Abort()
			return
		}
		if !conf.IsValidProductKey(key) {
			httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_INVALID", "产品标识 X-Product-Key 格式不合法")
			ctx.Abort()
			return
		}
		if cachedVal, ok := httpx.VerifiedProduct(ctx.Request.Context(), key); ok {
			if verified, valid := cachedVal.(ProductContext); valid && verified.Status == sharedmodel.ProductStatusReady {
				ctx.Set(ProductContextKey, verified)
				ctx.Set(httpx.ProductIDKey, verified.ID)
				ctx.Next()
				return
			}
		}
		resolved, found, err := m.resolve(ctx.Request.Context(), key)
		if err != nil {
			httpx.Failure(ctx, http.StatusInternalServerError, "INTERNAL_ERROR", "服务暂时不可用")
			ctx.Abort()
			return
		}
		if !found {
			httpx.Failure(ctx, http.StatusNotFound, "PRODUCT_NOT_FOUND", "指定产品不存在")
			ctx.Abort()
			return
		}
		if resolved.Status != sharedmodel.ProductStatusReady {
			httpx.Failure(ctx, http.StatusForbidden, "PRODUCT_UNAVAILABLE", "指定产品尚未就绪或已停用")
			ctx.Abort()
			return
		}
		ctx.Set(ProductContextKey, resolved)
		ctx.Set(httpx.ProductIDKey, resolved.ID)
		ctx.Next()
	}
}

// Invalidate 清除指定产品标识的本地与 Redis 共享缓存，供管理端启停产品时跨实例即时失效。
func (m *ProductResolverMiddleware) Invalidate(productKey string) {
	m.mu.Lock()
	if item, ok := m.cache[productKey]; ok {
		m.lru.Remove(item.element)
		delete(m.cache, productKey)
	}
	m.mu.Unlock()
	if m.redisCache != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = m.redisCache.Delete(ctx, rediskeys.ProductByKey(productKey))
	}
}

// resolve 优先经 Redis 共享缓存读取产品元数据；未配置 Redis 时自动回退至有界本地 LRU 缓存与 singleflight 回源。
func (m *ProductResolverMiddleware) resolve(ctx context.Context, productKey string) (ProductContext, bool, error) {
	if m.lookup == nil {
		return ProductContext{}, false, nil
	}
	if m.redisCache != nil {
		return redisx.GetOrLoad(ctx, m.redisCache, rediskeys.ProductByKey(productKey), redisx.CacheOptions{
			TTL:     60 * time.Second,
			NullTTL: 10 * time.Second,
		}, func(loadCtx context.Context) (ProductContext, bool, error) {
			resolved, lookupErr := m.lookup.LookupProductByKey(loadCtx, productKey)
			if errors.Is(lookupErr, ErrProductNotFound) {
				return ProductContext{}, false, nil
			}
			if lookupErr != nil {
				return ProductContext{}, false, lookupErr
			}
			return resolved, true, nil
		})
	}
	if cached, hit := m.getLocal(productKey, time.Now()); hit {
		return cached.ctx, cached.found, nil
	}

	result, err, _ := m.sfGroup.Do(productKey, func() (any, error) {
		resolved, lookupErr := m.lookup.LookupProductByKey(ctx, productKey)
		if errors.Is(lookupErr, ErrProductNotFound) {
			entry := cachedProduct{key: productKey, found: false, expiresAt: time.Now().Add(5 * time.Second)}
			m.putLocal(entry)
			return entry, nil
		}
		if lookupErr != nil {
			return nil, lookupErr
		}
		entry := cachedProduct{key: productKey, ctx: resolved, found: true, expiresAt: time.Now().Add(m.ttl)}
		m.putLocal(entry)
		return entry, nil
	})
	if err != nil {
		return ProductContext{}, false, err
	}
	entry := result.(cachedProduct)
	return entry.ctx, entry.found, nil
}

// getLocal 查询本地有界 LRU 缓存；命中未过期时刷新活跃度，命中已过期条目则立即删除。
func (m *ProductResolverMiddleware) getLocal(productKey string, now time.Time) (cachedProduct, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.cache[productKey]
	if !ok {
		return cachedProduct{}, false
	}
	if !now.Before(item.expiresAt) {
		m.lru.Remove(item.element)
		delete(m.cache, productKey)
		return cachedProduct{}, false
	}
	m.lru.MoveToFront(item.element)
	return *item, true
}

// putLocal 写入本地有界 LRU 缓存并淘汰已过期或超出容量上限的旧条目，防止内存无限增长。
func (m *ProductResolverMiddleware) putLocal(entry cachedProduct) {
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.cache[entry.key]; ok {
		existing.ctx = entry.ctx
		existing.found = entry.found
		existing.expiresAt = entry.expiresAt
		m.lru.MoveToFront(existing.element)
	} else {
		copied := entry
		copied.element = m.lru.PushFront(&copied)
		m.cache[entry.key] = &copied
	}
	m.evictOverflowLocked(now)
}

// evictOverflowLocked 在持锁状态下优先清理队尾已过期条目，并在超过容量上限时按 LRU 淘汰最久未用项。
func (m *ProductResolverMiddleware) evictOverflowLocked(now time.Time) {
	for m.lru.Len() > 0 {
		tail := m.lru.Back()
		item := tail.Value.(*cachedProduct)
		if now.Before(item.expiresAt) && m.lru.Len() <= m.maxLocalCache {
			break
		}
		m.lru.Remove(tail)
		delete(m.cache, item.key)
	}
}

// GetProductContext 从 Gin 上下文中提取已校验的 ProductContext。
func GetProductContext(ctx *gin.Context) (ProductContext, bool) {
	value, ok := ctx.Get(ProductContextKey)
	if !ok {
		return ProductContext{}, false
	}
	resolved, ok := value.(ProductContext)
	return resolved, ok
}
