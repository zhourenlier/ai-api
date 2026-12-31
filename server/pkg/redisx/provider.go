package redisx

import "github.com/google/wire"

// ProviderSet 聚合 Redis 客户端、缓存、分布式锁、限流器、短信与拼图原子存储供 Wire 依赖注入使用。
var ProviderSet = wire.NewSet(
	NewClient,
	NewCache,
	NewLocker,
	NewRateLimiter,
	NewAdminSecurityStore,
	NewAlertDeduplicator,
	NewDAUStore,
	NewSMSStore,
	NewEmailStore,
	NewCaptchaStore,
	NewOAuthStore,
)
