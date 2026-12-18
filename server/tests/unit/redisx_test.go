package unit

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"project.com/conf"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
)

func TestRedisxKeyPrefixAndDegradedFallback(t *testing.T) {
	client, cleanup := redisx.NewClientFromConfig(conf.Redis{Prefix: "project"}, nil)
	defer cleanup()

	if client.Enabled() {
		t.Fatal("expected disabled client when addr is empty")
	}
	if got := client.Key(rediskeys.ProductByKey("test")); got != "project:product:key:test" {
		t.Fatalf("unexpected prefixed key: %s", got)
	}
	if got := client.Key(rediskeys.LockMaintenanceProduct(7)); got != "project:lock:maintenance:product:7" {
		t.Fatalf("unexpected lock key: %s", got)
	}

	cache := redisx.NewCache(client)
	var calls int32
	val, found, err := redisx.GetOrLoad(context.Background(), cache, rediskeys.ProductByID(1), redisx.CacheOptions{
		TTL:     time.Minute,
		NullTTL: 10 * time.Second,
	}, func(context.Context) (string, bool, error) {
		atomic.AddInt32(&calls, 1)
		return "ok", true, nil
	})
	if err != nil || !found || val != "ok" || atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("degraded cache fallback failed: val=%q found=%v err=%v calls=%d", val, found, err, calls)
	}

	locker := redisx.NewLocker(client)
	ran := false
	if err := locker.WithLock(context.Background(), rediskeys.LockProductCreate("test"), redisx.LockOptions{TTL: 5 * time.Second}, func(context.Context) error {
		ran = true
		return nil
	}); err != nil || !ran {
		t.Fatalf("degraded locker failed: ran=%v err=%v", ran, err)
	}
}

func TestRedisxLiveCacheAndDistributedLock(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run live redis cache and lock verification")
	}
	password := os.Getenv("TEST_REDIS_PASSWORD")
	client, cleanup := redisx.NewClientFromConfig(conf.Redis{
		Addr:         addr,
		Password:     password,
		Prefix:       "project_test_unit",
		DB:           0,
		ReadTimeout:  200 * time.Millisecond,
		WriteTimeout: 200 * time.Millisecond,
	}, nil)
	defer cleanup()

	ctx := context.Background()
	if err := client.Ping(ctx); err != nil {
		t.Fatalf("ping live redis failed: %v", err)
	}

	cache := redisx.NewCache(client)
	key := rediskeys.ProductByKey("unit_probe")
	_ = cache.Delete(ctx, key)
	defer func() { _ = cache.Delete(ctx, key) }()

	var loads int32
	loader := func(context.Context) (string, bool, error) {
		atomic.AddInt32(&loads, 1)
		return "cached_product", true, nil
	}
	v1, ok1, err1 := redisx.GetOrLoad(ctx, cache, key, redisx.CacheOptions{TTL: 10 * time.Second, NullTTL: 5 * time.Second}, loader)
	v2, ok2, err2 := redisx.GetOrLoad(ctx, cache, key, redisx.CacheOptions{TTL: 10 * time.Second, NullTTL: 5 * time.Second}, loader)
	if err1 != nil || err2 != nil || !ok1 || !ok2 || v1 != "cached_product" || v2 != "cached_product" || atomic.LoadInt32(&loads) != 1 {
		t.Fatalf("expected 1 db load + 1 redis hit, got loads=%d v1=%q v2=%q err1=%v err2=%v", loads, v1, v2, err1, err2)
	}

	// 验证防穿透空值缓存
	nullKey := rediskeys.ProductByKey("unit_missing")
	_ = cache.Delete(ctx, nullKey)
	defer func() { _ = cache.Delete(ctx, nullKey) }()
	var nullLoads int32
	nullLoader := func(context.Context) (string, bool, error) {
		atomic.AddInt32(&nullLoads, 1)
		return "", false, nil
	}
	_, f1, _ := redisx.GetOrLoad(ctx, cache, nullKey, redisx.CacheOptions{TTL: 10 * time.Second, NullTTL: 5 * time.Second}, nullLoader)
	_, f2, _ := redisx.GetOrLoad(ctx, cache, nullKey, redisx.CacheOptions{TTL: 10 * time.Second, NullTTL: 5 * time.Second}, nullLoader)
	if f1 || f2 || atomic.LoadInt32(&nullLoads) != 1 {
		t.Fatalf("expected cached null sentinel to stop second db load, got nullLoads=%d", nullLoads)
	}

	// 验证分布式锁互斥与 Lua 原子解锁
	locker := redisx.NewLocker(client)
	lockKey := rediskeys.LockProductCreate("unit_lock")
	h1, err := locker.TryLock(ctx, lockKey, redisx.LockOptions{TTL: 5 * time.Second, AutoRenew: true})
	if err != nil {
		t.Fatalf("expected first lock acquire to succeed, got %v", err)
	}
	if _, err := locker.TryLock(ctx, lockKey, redisx.LockOptions{TTL: 5 * time.Second}); !errors.Is(err, redisx.ErrLockNotAcquired) {
		t.Fatalf("expected ErrLockNotAcquired for concurrent contender, got %v", err)
	}
	if err := h1.Unlock(ctx); err != nil {
		t.Fatalf("unlock failed: %v", err)
	}
	h2, err := locker.TryLock(ctx, lockKey, redisx.LockOptions{TTL: 5 * time.Second})
	if err != nil {
		t.Fatalf("expected lock re-acquire after unlock to succeed, got %v", err)
	}
	_ = h2.Unlock(ctx)
}
