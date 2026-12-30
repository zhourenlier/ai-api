package redisx

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

const nullSentinel = "__REDISX_NULL__"

// ErrCacheMiss 表示目标 Key 在 Redis 中不存在。
var ErrCacheMiss = errors.New("cache miss")

// ErrCachedNull 表示目标 Key 命中了防穿透空值占位哨兵。
var ErrCachedNull = errors.New("cached null sentinel")

// CacheOptions 描述单次 GetOrLoad 缓存读取的 TTL 与防穿透策略。
type CacheOptions struct {
	TTL     time.Duration
	NullTTL time.Duration
}

// Cache 封装基于 JSON 的通用高频查询缓存，内置 singleflight 防击穿、空值防穿透、TTL 抖动防雪崩与异常降级。
type Cache struct {
	client  *Client
	sfGroup singleflight.Group
}

// NewCache 基于统一 Redis Client 创建缓存操作器。
func NewCache(client *Client) *Cache {
	return &Cache{client: client}
}

// GetBytes 读取原始缓存字节；若命中空值占位则返回 ErrCachedNull，未命中返回 ErrCacheMiss。
func (c *Cache) GetBytes(ctx context.Context, key string) ([]byte, error) {
	if c == nil || !c.client.Enabled() {
		return nil, ErrCacheMiss
	}
	raw, err := c.client.rdb.Get(ctx, c.client.Key(key)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrCacheMiss
	}
	if err != nil {
		c.client.logger.Warn("redis cache get degraded", "key", key, "error", err)
		return nil, ErrCacheMiss
	}
	if string(raw) == nullSentinel {
		return nil, ErrCachedNull
	}
	return raw, nil
}

// SetJSON 将任意可序列化对象编码为 JSON 并写入 Redis，自动施加 ±10% TTL 随机抖动防止缓存雪崩。
func (c *Cache) SetJSON(ctx context.Context, key string, value any, ttl time.Duration) error {
	if c == nil || !c.client.Enabled() || ttl <= 0 {
		return nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := c.client.rdb.Set(ctx, c.client.Key(key), encoded, jitterTTL(ttl)).Err(); err != nil {
		c.client.logger.Warn("redis cache set degraded", "key", key, "error", err)
		return err
	}
	return nil
}

// SetNull 写入防穿透空值占位符，防止高频查询不存在资源穿透打垮数据库。
func (c *Cache) SetNull(ctx context.Context, key string, ttl time.Duration) error {
	if c == nil || !c.client.Enabled() || ttl <= 0 {
		return nil
	}
	if err := c.client.rdb.Set(ctx, c.client.Key(key), nullSentinel, ttl).Err(); err != nil {
		c.client.logger.Warn("redis cache set-null degraded", "key", key, "error", err)
		return err
	}
	return nil
}

// Delete 主动删除一个或多个缓存 Key，在数据写入或状态变更后保证跨实例缓存一致。
func (c *Cache) Delete(ctx context.Context, keys ...string) error {
	if c == nil || !c.client.Enabled() || len(keys) == 0 {
		return nil
	}
	fullKeys := make([]string, 0, len(keys))
	for _, key := range keys {
		if key != "" {
			fullKeys = append(fullKeys, c.client.Key(key))
		}
	}
	if len(fullKeys) == 0 {
		return nil
	}
	if err := c.client.rdb.Del(ctx, fullKeys...).Err(); err != nil {
		c.client.logger.Warn("redis cache delete degraded", "keys", keys, "error", err)
		return err
	}
	return nil
}

// DeleteDetached 基于 context.WithoutCancel 派生独立短超时上下文执行缓存失效，避免主请求取消导致脏缓存残留。
func (c *Cache) DeleteDetached(ctx context.Context, timeout time.Duration, keys ...string) error {
	if c == nil || !c.client.Enabled() || len(keys) == 0 {
		return nil
	}
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	return c.Delete(cacheCtx, keys...)
}

type loadedResult[T any] struct {
	value T
	found bool
}

// GetOrLoad 先查 Redis 缓存，未命中时经 singleflight 合并回源调用 loader，并自动回填值或防穿透空值占位。
func GetOrLoad[T any](ctx context.Context, cache *Cache, key string, opts CacheOptions, loader func(context.Context) (T, bool, error)) (T, bool, error) {
	var zero T
	if cache != nil && cache.client.Enabled() {
		raw, err := cache.GetBytes(ctx, key)
		if err == nil {
			var decoded T
			if unmarshalErr := json.Unmarshal(raw, &decoded); unmarshalErr == nil {
				return decoded, true, nil
			}
		} else if errors.Is(err, ErrCachedNull) {
			return zero, false, nil
		}
	}

	if cache == nil {
		return loader(ctx)
	}
	res, err, _ := cache.sfGroup.Do(key, func() (any, error) {
		val, found, loadErr := loader(ctx)
		if loadErr != nil {
			return nil, loadErr
		}
		if !found {
			if opts.NullTTL > 0 {
				_ = cache.SetNull(ctx, key, opts.NullTTL)
			}
			return loadedResult[T]{found: false}, nil
		}
		if opts.TTL > 0 {
			_ = cache.SetJSON(ctx, key, val, opts.TTL)
		}
		return loadedResult[T]{value: val, found: true}, nil
	})
	if err != nil {
		return zero, false, err
	}
	typed := res.(loadedResult[T])
	return typed.value, typed.found, nil
}

// jitterTTL 对缓存有效期施加 ±10% 随机抖动，防止批量 Key 同时过期引发缓存雪崩。
func jitterTTL(ttl time.Duration) time.Duration {
	if ttl < 2*time.Second {
		return ttl
	}
	spread := int64(ttl / 10)
	if spread <= 0 {
		return ttl
	}
	delta := rand.Int64N(spread*2+1) - spread
	return ttl + time.Duration(delta)
}
