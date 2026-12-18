package messaging

import "github.com/google/wire"

// ProviderSet 聚合 RabbitMQ 客户端构造器供 Wire 注入使用。
var ProviderSet = wire.NewSet(New)
