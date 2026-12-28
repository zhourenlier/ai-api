// Package server 负责创建公共网关服务的 Gin 引擎、挂载通用中间件并注册路由。
package server

import "github.com/google/wire"

// ProviderSet 暴露公共网关 HTTP 引擎构造函数给 Wire 组合根。
var ProviderSet = wire.NewSet(New)
