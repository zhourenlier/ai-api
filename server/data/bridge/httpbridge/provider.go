package httpbridge

import "github.com/google/wire"

// ProviderSet 聚合 HTTP 服务共享的主库查询适配器供 Wire 注入使用。
var ProviderSet = wire.NewSet(NewMasterLookupAdapter)
