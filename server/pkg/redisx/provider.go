package redisx

import "github.com/google/wire"

// ProviderSet 聚合 Redis 客户端、缓存与分布式锁管理器供 Wire 依赖注入使用。
var ProviderSet = wire.NewSet(
	NewClient,
	NewCache,
	NewLocker,
)
