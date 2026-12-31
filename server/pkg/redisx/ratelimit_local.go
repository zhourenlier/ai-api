package redisx

import (
	"container/list"
	"hash/fnv"
	"math"
	"sync"
	"time"
)

const localRateLimitShardCount = 16

type localTokenBucket struct {
	key       string
	tokens    float64
	lastMs    int64
	expiresAt int64
	element   *list.Element
}

type localRateLimitShard struct {
	mu      sync.Mutex
	maxSize int
	entries map[string]*localTokenBucket
	lru     *list.List
}

// localTokenBucketLimiter 提供零外部依赖的 16 分片有界 LRU 进程内令牌桶限流器，供 Redis 异常时安全降级使用。
type localTokenBucketLimiter struct {
	shards [localRateLimitShardCount]localRateLimitShard
	ratio  float64
}

// newLocalTokenBucketLimiter 创建指定每分片容量上限与降级阈值比例的本地有界 LRU 限流器。
func newLocalTokenBucketLimiter(shardLimit int, ratio float64) *localTokenBucketLimiter {
	if shardLimit <= 0 {
		shardLimit = 1024
	}
	if ratio <= 0 || ratio > 1 {
		ratio = 1.0
	}
	limiter := &localTokenBucketLimiter{ratio: ratio}
	for i := range limiter.shards {
		limiter.shards[i] = localRateLimitShard{
			maxSize: shardLimit,
			entries: make(map[string]*localTokenBucket),
			lru:     list.New(),
		}
	}
	return limiter
}

// Allow 在本地分片内执行一次令牌桶判定，优先清理过期条目并在超容量时按 LRU 淘汰最久未用桶。
func (l *localTokenBucketLimiter) Allow(key string, rule RateRule, nowMs int64) RateDecision {
	limit := int(math.Ceil(float64(rule.Limit) * l.ratio))
	if limit < 1 {
		limit = 1
	}
	burst := rule.EffectiveBurst()
	burst = int(math.Ceil(float64(burst) * l.ratio))
	if burst < 1 {
		burst = 1
	}
	windowMs := rule.Window.Milliseconds()
	if windowMs <= 0 {
		windowMs = time.Minute.Milliseconds()
	}
	refillPerMs := float64(limit) / float64(windowMs)
	fullRefillMs := int64(math.Ceil(float64(burst) / refillPerMs))
	ttlMs := fullRefillMs + 1000

	shard := &l.shards[hashBucketKey(key)%localRateLimitShardCount]
	shard.mu.Lock()
	defer shard.mu.Unlock()

	bucket, ok := shard.entries[key]
	if !ok || nowMs >= bucket.expiresAt {
		if !ok {
			bucket = &localTokenBucket{key: key}
			bucket.element = shard.lru.PushFront(bucket)
			shard.entries[key] = bucket
		} else {
			shard.lru.MoveToFront(bucket.element)
		}
		bucket.tokens = float64(burst)
		bucket.lastMs = nowMs
	} else {
		shard.lru.MoveToFront(bucket.element)
		elapsed := nowMs - bucket.lastMs
		if elapsed > 0 {
			bucket.tokens += float64(elapsed) * refillPerMs
			if bucket.tokens > float64(burst) {
				bucket.tokens = float64(burst)
			}
			bucket.lastMs = nowMs
		}
	}

	allowed := false
	retryAfterMs := int64(0)
	if bucket.tokens >= 1.0 {
		bucket.tokens -= 1.0
		allowed = true
	} else {
		retryAfterMs = int64(math.Ceil((1.0 - bucket.tokens) / refillPerMs))
		if retryAfterMs < 1 {
			retryAfterMs = 1
		}
	}
	remaining := int(math.Floor(bucket.tokens))
	if remaining < 0 {
		remaining = 0
	}
	resetMs := int64(math.Ceil((float64(burst) - bucket.tokens) / refillPerMs))
	if resetMs < 0 {
		resetMs = 0
	}
	bucket.expiresAt = nowMs + ttlMs
	evictShardOverflowLocked(shard, nowMs)

	return RateDecision{
		Allowed:      allowed,
		Remaining:    remaining,
		RetryAfterMs: retryAfterMs,
		ResetMs:      resetMs,
		Degraded:     true,
	}
}

// EntryCount 返回全部分片当前缓存的令牌桶总数，供内存上限与淘汰单测断言。
func (l *localTokenBucketLimiter) EntryCount() int {
	total := 0
	for i := range l.shards {
		shard := &l.shards[i]
		shard.mu.Lock()
		total += len(shard.entries)
		shard.mu.Unlock()
	}
	return total
}

// evictShardOverflowLocked 在持锁状态下从 LRU 队尾清理过期条目及超出单分片容量上限的旧条目。
func evictShardOverflowLocked(shard *localRateLimitShard, nowMs int64) {
	for shard.lru.Len() > 0 {
		tail := shard.lru.Back()
		item := tail.Value.(*localTokenBucket)
		if nowMs < item.expiresAt && shard.lru.Len() <= shard.maxSize {
			break
		}
		shard.lru.Remove(tail)
		delete(shard.entries, item.key)
	}
}

// hashBucketKey 使用 FNV-1a 将限流键均匀散列至固定分片下标。
func hashBucketKey(key string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return h.Sum32()
}
