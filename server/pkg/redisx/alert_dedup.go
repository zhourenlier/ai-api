package redisx

import (
	"context"
	"strings"
	"sync"
	"time"

	rediskeys "project.com/pkg/redisx/keys"
)

const localAlertDedupMaxEntries = 1024

// AlertDeduplicator 基于 Redis SET NX EX 提供告警静默去重；Redis 不可用时自动降级为进程内有界去重表。
type AlertDeduplicator struct {
	client *Client
	mu     sync.Mutex
	local  map[string]time.Time
}

// NewAlertDeduplicator 创建带本地有界降级能力的告警静默去重器。
func NewAlertDeduplicator(client *Client) *AlertDeduplicator {
	return &AlertDeduplicator{
		client: client,
		local:  make(map[string]time.Time),
	}
}

// Allow 判断给定告警键在静默窗口内是否允许发送；允许则立即占位并返回 true，已静默返回 false。
func (d *AlertDeduplicator) Allow(ctx context.Context, alertKey string, window time.Duration) bool {
	trimmed := strings.TrimSpace(alertKey)
	if d == nil || trimmed == "" || window <= 0 {
		return true
	}
	if d.client != nil && d.client.Enabled() {
		key := d.client.Key(rediskeys.AlertSilence(trimmed))
		ok, err := d.client.rdb.SetNX(ctx, key, "1", window).Result()
		if err == nil {
			return ok
		}
	}
	return d.allowLocal(trimmed, window)
}

// allowLocal 在 Redis 不可用时使用有界内存映射执行静默窗口去重，防止告警风暴与内存泄漏。
func (d *AlertDeduplicator) allowLocal(alertKey string, window time.Duration) bool {
	now := time.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	if expireAt, exists := d.local[alertKey]; exists && now.Before(expireAt) {
		return false
	}
	if len(d.local) >= localAlertDedupMaxEntries {
		for k, exp := range d.local {
			if !now.Before(exp) {
				delete(d.local, k)
			}
		}
		if len(d.local) >= localAlertDedupMaxEntries {
			clear(d.local)
		}
	}
	d.local[alertKey] = now.Add(window)
	return true
}
