# HTTP 公共中间件与共享能力 (`server/pkg/httpmw`)

## 职责

承载跨 HTTP 服务（`admin`、`api`、`common`）复用的无具体业务域耦合的传输层中间件与辅助能力，统一经 `httpmw.ProviderSet` 与标准构造函数注入。

## 文件与子包划分

- `health.go`：健康检查服务名封装。
- `middleware.go`：通用 Recovery、`X-Request-ID` 追踪、JSON 结构化访问日志（含 `product_id` 与内存聚合子请求标识 `batch_sub`）以及 CORS 白名单（暴露 `X-Request-ID, X-Encrypted, Retry-After`）。
- `product_context.go`：`ResolveProduct` 独立中间件（外部 `X-Product-Key` 转为内部整数 `ProductContext.ID`，优先走 Redis 60s 共享缓存 + 10s 空值防穿透，无 Redis 时回退本地 30s 缓存）。
- `maintenance.go`：`CheckProductMaintenance` 独立中间件（按整数 `productId` 走 Redis 30s 共享缓存 + 写后即时失效，开启维护时返回 `503 SERVICE_MAINTENANCE`）。
- `user_auth.go` & `internal_auth.go`：`OptionalUserAuth`（含面向公开路由的零 IO `InternalOnlyHandler`）、`RequireUserAuth` 及内部子系统 `sysKey` 鉴权中间件。
- `device_context.go`、`ratelimit.go` & `crypto_middleware.go`：设备上下文解析、多维度 HTTP 限流（`sysKey` 独立桶、`dry_run` 模式与 `SetTrustedProxies`，置于 `CryptoTransport` 之前）与传输层混合加解密中间件。
- `context_require.go`：`RequireProductContext` 与 `RequireUserPrincipal` 必选上下文读取与统一 400/401 响应辅助。
- `provider.go`：Wire `ProviderSet` 聚合。
- `batch/`：进程内只读聚合查询（Batch Query）执行引擎子包。

## 依赖边界与禁止事项

- 仅依赖 `conf`、`pkg/*` 与标准库/Gin；严禁依赖 `services/*`、`data/*` 或 Ent。
- 严禁混入单服务专属业务逻辑，不得直接注册具体业务路由。
