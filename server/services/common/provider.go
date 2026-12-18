package common

import "github.com/google/wire"

// ProviderSet 暴露所有 HTTP 服务进程共享的基础健康检查与通用中间件能力。
var ProviderSet = wire.NewSet(NewHealth, NewMiddleware)
