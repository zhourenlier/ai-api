package bridge

import "github.com/google/wire"

// ProviderSet 聚合无 HTTP 依赖的跨服务共享适配器供 Wire 装配使用。
var ProviderSet = wire.NewSet(
	NewOutboxStoreAdapter,
	NewProductMetaAdapter,
	NewFallbackPublisher,
)
