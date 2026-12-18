# HTTP 共享服务能力 (`server/services/common`)

## 职责

承载跨 HTTP 服务（`admin`、`api`）复用的无具体业务域耦合的传输层能力，统一经 `common.ProviderSet` 与标准构造函数注入。

## 文件与子包划分

- `health.go`：健康检查服务名封装。
- `middleware.go`：通用 Recovery、`X-Request-ID` 追踪、JSON 结构化访问日志（含 `product_id` 与内存聚合子请求标识 `batch_sub`）以及 CORS 白名单。
- `product_context.go`：`ResolveProduct` 独立中间件（外部 `X-Product-Key` 转为内部整数 `ProductContext.ID`，优先走 Redis 60s 共享缓存 + 10s 空值防穿透，同批次聚合子请求零网络开销复用，无 Redis 时回退本地 30s 缓存）。
- `maintenance.go`：`CheckProductMaintenance` 独立中间件（按整数 `productId` 走 Redis 30s 共享缓存 + 写后即时失效，无 Redis 时回退本地 3s 缓存，开启维护时返回 `503 SERVICE_MAINTENANCE`）。
- `provider.go`：Wire `ProviderSet` 聚合。
- `batch/`：进程内只读聚合查询（Batch Query）执行引擎子包，支持并发子路由分发、单路由独立授权校验、外层已验上下文安全透传与防递归保护。

## 依赖边界与禁止事项

- 仅依赖 `conf`、`pkg/httpx`、`pkg/redisx` 与标准库/Gin；严禁依赖 `admin`/`api`/`worker`、数据层或 Ent。
- 严禁混入单服务专属逻辑（如管理端专属写审计遥测应保留在 `services/admin/internal/server`），不得直接注册具体业务路由。
