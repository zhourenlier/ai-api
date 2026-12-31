package redisx

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"log/slog"
	"math"
	"strings"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"project.com/conf"
	"project.com/pkg/observability"
	rediskeys "project.com/pkg/redisx/keys"
)

// RateRule 描述单次限流判定使用的作用域、窗口配额与突发容量。
type RateRule struct {
	Scope  string
	Limit  int
	Window time.Duration
	Burst  int
}

// EffectiveBurst 返回生效的突发容量，未显式设置或非正值时回退为 Limit。
func (r RateRule) EffectiveBurst() int {
	if r.Burst > 0 {
		return r.Burst
	}
	return r.Limit
}

// RateDecision 描述限流器对单次请求的原子判定结果（不含 Redis 内部细节）。
type RateDecision struct {
	Allowed      bool
	Remaining    int
	RetryAfterMs int64
	ResetMs      int64
	Degraded     bool
}

// RetryAfterSeconds 返回向上取整后的正整数秒 Retry-After 值（放行时返回 0）。
func (d RateDecision) RetryAfterSeconds() int {
	if d.Allowed {
		return 0
	}
	sec := int(math.Ceil(float64(d.RetryAfterMs) / 1000.0))
	if sec < 1 {
		return 1
	}
	return sec
}

// RateLimiter 定义跨服务与业务层复用的平台无关限流窄接口（隔离底层 go-redis）。
type RateLimiter interface {
	Allow(ctx context.Context, rule RateRule, dimension, id string) (RateDecision, error)
}

// rateLimitLua 采用 Redis 5.x 完全兼容指令（HMGET/HMSET/PEXPIRE）实现单 RTT 原子令牌桶。
// 时间戳由 Go 端传入以保证脚本纯确定性，不使用 KEEPTTL、GETDEL 或 TIME 等高版本/非确定性指令。
const rateLimitLua = `
local key = KEYS[1]
local limit = tonumber(ARGV[1])
local window_ms = tonumber(ARGV[2])
local burst = tonumber(ARGV[3])
local now_ms = tonumber(ARGV[4])
local refill_per_ms = limit / window_ms

local state = redis.call('HMGET', key, 'tokens', 'ts')
local tokens = tonumber(state[1])
local last_ms = tonumber(state[2])

if tokens == nil or last_ms == nil then
  tokens = burst
  last_ms = now_ms
else
  local elapsed = now_ms - last_ms
  if elapsed > 0 then
    tokens = math.min(burst, tokens + elapsed * refill_per_ms)
    last_ms = now_ms
  end
end

local allowed = 0
local retry_after_ms = 0
if tokens >= 1 then
  tokens = tokens - 1
  allowed = 1
else
  retry_after_ms = math.ceil((1 - tokens) / refill_per_ms)
  if retry_after_ms < 1 then
    retry_after_ms = 1
  end
end

local remaining = math.floor(tokens)
if remaining < 0 then
  remaining = 0
end
local reset_ms = math.ceil((burst - tokens) / refill_per_ms)
if reset_ms < 0 then
  reset_ms = 0
end
local ttl_ms = math.ceil(burst / refill_per_ms) + 1000

redis.call('HMSET', key, 'tokens', tostring(tokens), 'ts', tostring(last_ms))
redis.call('PEXPIRE', key, ttl_ms)
return {allowed, remaining, retry_after_ms, reset_ms}
`

var rateLimitLuaSHA = func() string {
	sum := sha1.Sum([]byte(rateLimitLua))
	return hex.EncodeToString(sum[:])
}()

const fallbackWarnThrottleNanos = int64(30 * time.Second)

// RedisRateLimiter 基于 Redis 原子 Lua 令牌桶执行分布式限流，Redis 未配置或故障时自动降级至本地有界 LRU。
type RedisRateLimiter struct {
	client     *Client
	local      *localTokenBucketLimiter
	metrics    *observability.Metrics
	logger     *slog.Logger
	lastWarnAt atomic.Int64
	nowFunc    func() time.Time
}

// NewRateLimiter 按全局配置创建带本地 16 分片有界 LRU 自动降级的 Redis 原子限流器。
func NewRateLimiter(client *Client, config *conf.Configs, metrics *observability.Metrics, logger *slog.Logger) RateLimiter {
	if logger == nil {
		logger = slog.Default()
	}
	shardLimit := conf.DefaultRateLimitShardLimit
	ratio := conf.DefaultRateLimitFallbackRatio
	if config != nil {
		if config.RateLimit.LocalShardLimit > 0 {
			shardLimit = config.RateLimit.LocalShardLimit
		}
		if config.RateLimit.LocalFallbackRatio > 0 && config.RateLimit.LocalFallbackRatio <= 1 {
			ratio = config.RateLimit.LocalFallbackRatio
		}
	}
	return &RedisRateLimiter{
		client:  client,
		local:   newLocalTokenBucketLimiter(shardLimit, ratio),
		metrics: metrics,
		logger:  logger,
		nowFunc: time.Now,
	}
}

// Allow 执行一次原子令牌桶判定；rule.Limit <= 0 或窗口无效时直接放行，Redis 异常时自动降级至本地限流器。
func (r *RedisRateLimiter) Allow(ctx context.Context, rule RateRule, dimension, id string) (RateDecision, error) {
	if rule.Limit <= 0 || rule.Window <= 0 || strings.TrimSpace(id) == "" {
		return RateDecision{Allowed: true, Remaining: rule.Limit}, nil
	}
	burst := rule.EffectiveBurst()
	if burst < 1 {
		burst = 1
	}
	logicalKey := rediskeys.RateLimit(rule.Scope, dimension, id)
	fullKey := r.client.Key(logicalKey)
	nowMs := r.nowFunc().UnixMilli()

	if !r.client.Enabled() {
		r.recordFallback(rule.Scope, dimension, nil)
		return r.local.Allow(fullKey, rule, nowMs), nil
	}

	windowMs := rule.Window.Milliseconds()
	if windowMs <= 0 {
		windowMs = time.Second.Milliseconds()
	}
	args := []any{rule.Limit, windowMs, burst, nowMs}
	raw, err := r.evalRateLimit(ctx, fullKey, args)
	if err != nil {
		r.recordFallback(rule.Scope, dimension, err)
		return r.local.Allow(fullKey, rule, nowMs), nil
	}
	return parseRateLimitResult(raw), nil
}

// evalRateLimit 优先通过 EVALSHA 执行原子脚本，遇 NOSCRIPT 时自动回退 EVAL 重新加载缓存。
func (r *RedisRateLimiter) evalRateLimit(ctx context.Context, key string, args []any) (any, error) {
	res, err := r.client.rdb.EvalSha(ctx, rateLimitLuaSHA, []string{key}, args...).Result()
	if err != nil && strings.Contains(strings.ToUpper(err.Error()), "NOSCRIPT") {
		return r.client.rdb.Eval(ctx, rateLimitLua, []string{key}, args...).Result()
	}
	return res, err
}

// recordFallback 累加降级指标并按 30 秒节流窗口输出脱敏 WARN 日志，防止 Redis 抖动期日志风暴。
func (r *RedisRateLimiter) recordFallback(scope, dimension string, err error) {
	if r.metrics != nil {
		r.metrics.Increment(observability.RateLimitRedisFallback)
	}
	nowNanos := r.nowFunc().UnixNano()
	prev := r.lastWarnAt.Load()
	if nowNanos-prev < fallbackWarnThrottleNanos {
		return
	}
	if !r.lastWarnAt.CompareAndSwap(prev, nowNanos) {
		return
	}
	if r.logger != nil {
		if err != nil {
			r.logger.Warn("rate limit degraded to local bounded lru",
				"scope", scope,
				"dimension", dimension,
				"error", err,
			)
			return
		}
		r.logger.Warn("rate limit running in local bounded lru mode (redis disabled)",
			"scope", scope,
			"dimension", dimension,
		)
	}
}

// parseRateLimitResult 将 Lua 返回的 4 元素整数数组安全转换为 RateDecision。
func parseRateLimitResult(raw any) RateDecision {
	items, ok := raw.([]any)
	if !ok || len(items) < 4 {
		return RateDecision{Allowed: true}
	}
	allowed := toInt64(items[0]) == 1
	return RateDecision{
		Allowed:      allowed,
		Remaining:    int(toInt64(items[1])),
		RetryAfterMs: toInt64(items[2]),
		ResetMs:      toInt64(items[3]),
	}
}

// toInt64 安全提取 Redis Lua 返回的整数或数字类型。
func toInt64(value any) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	default:
		return 0
	}
}

// _ 确保编译期验证 RedisRateLimiter 与 go-redis 客户端契约兼容。
var _ RateLimiter = (*RedisRateLimiter)(nil)
var _ = redis.Nil
