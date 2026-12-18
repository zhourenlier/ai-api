package redisx

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// ErrLockNotAcquired 表示分布式锁当前已被其他请求或节点持有。
var ErrLockNotAcquired = errors.New("distributed lock not acquired")

var (
	unlockScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("DEL", KEYS[1])
end
return 0
`)
	renewScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("PEXPIRE", KEYS[1], ARGV[2])
end
return 0
`)
)

// LockOptions 描述分布式锁的过期时间、等待重试策略与是否启用 Watchdog 自动续期。
type LockOptions struct {
	TTL           time.Duration
	WaitTimeout   time.Duration
	RetryInterval time.Duration
	AutoRenew     bool
}

// Locker 封装基于 Redis SET NX PX + Lua 原子解锁/续期的分布式锁管理器。
type Locker struct {
	client *Client
}

// NewLocker 基于统一 Redis Client 创建分布式锁管理器。
func NewLocker(client *Client) *Locker {
	return &Locker{client: client}
}

// LockHandle 表示已成功持有的分布式锁句柄，调用 Unlock 可停止续期并原子释放锁。
type LockHandle struct {
	client   *Client
	fullKey  string
	token    string
	stopOnce sync.Once
	stopCh   chan struct{}
}

// TryLock 尝试立即抢占一次分布式锁；若已被占用返回 ErrLockNotAcquired。
// 当 Redis 未启用（例如无外部依赖的本地单测）时，返回空操作句柄确保主流程可测试。
func (l *Locker) TryLock(ctx context.Context, key string, opts LockOptions) (*LockHandle, error) {
	if l == nil || !l.client.Enabled() {
		return &LockHandle{}, nil
	}
	ttl := opts.TTL
	if ttl <= 0 {
		ttl = 10 * time.Second
	}
	fullKey := l.client.Key(key)
	token := uuid.NewString()
	ok, err := l.client.rdb.SetNX(ctx, fullKey, token, ttl).Result()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrLockNotAcquired
	}
	handle := &LockHandle{
		client:  l.client,
		fullKey: fullKey,
		token:   token,
		stopCh:  make(chan struct{}),
	}
	if opts.AutoRenew {
		handle.startWatchdog(ctx, ttl)
	}
	return handle, nil
}

// Lock 在 WaitTimeout 时间内按 RetryInterval 轮询抢占分布式锁，超时未抢到返回 ErrLockNotAcquired。
func (l *Locker) Lock(ctx context.Context, key string, opts LockOptions) (*LockHandle, error) {
	handle, err := l.TryLock(ctx, key, opts)
	if err == nil || !errors.Is(err, ErrLockNotAcquired) || opts.WaitTimeout <= 0 {
		return handle, err
	}
	interval := opts.RetryInterval
	if interval <= 0 {
		interval = 50 * time.Millisecond
	}
	deadline := time.NewTimer(opts.WaitTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			return nil, ErrLockNotAcquired
		case <-ticker.C:
			handle, err = l.TryLock(ctx, key, opts)
			if err == nil || !errors.Is(err, ErrLockNotAcquired) {
				return handle, err
			}
		}
	}
}

// WithLock 抢占分布式锁并在回调执行完毕后自动原子释放锁。
func (l *Locker) WithLock(ctx context.Context, key string, opts LockOptions, fn func(context.Context) error) error {
	handle, err := l.Lock(ctx, key, opts)
	if err != nil {
		return err
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = handle.Unlock(releaseCtx)
	}()
	return fn(ctx)
}

// Unlock 停止看门狗协程并通过 Lua 脚本原子校验 token 后删除锁，防止误删其他持有者的锁。
func (h *LockHandle) Unlock(ctx context.Context) error {
	if h == nil || h.client == nil || !h.client.Enabled() || h.fullKey == "" {
		return nil
	}
	h.stopOnce.Do(func() {
		if h.stopCh != nil {
			close(h.stopCh)
		}
	})
	return unlockScript.Run(ctx, h.client.rdb, []string{h.fullKey}, h.token).Err()
}

// startWatchdog 启动后台看门狗协程，每隔 TTL/3 校验 token 并续期，直至主动解锁或上下文取消。
func (h *LockHandle) startWatchdog(ctx context.Context, ttl time.Duration) {
	interval := ttl / 3
	if interval < 500*time.Millisecond {
		interval = 500 * time.Millisecond
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-h.stopCh:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				renewCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				res, err := renewScript.Run(renewCtx, h.client.rdb, []string{h.fullKey}, h.token, ttl.Milliseconds()).Int64()
				cancel()
				if err != nil || res == 0 {
					return
				}
			}
		}
	}()
}
