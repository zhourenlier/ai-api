# Common HTTP 引擎装配层 (`server/services/common/internal/server`)

## 职责

创建 `services/common` 的 Gin 引擎，挂载通用 Recovery、RequestID、访问日志与 CORS 中间件并注册公共网关路由。
