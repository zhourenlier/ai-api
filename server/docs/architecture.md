# 后端架构

## 分层、模块化封装与组合根

HTTP 服务依赖只能由 `cmd → internal/server → api/router → api/v1 → internal/biz → internal/repository → data/pkg` 向下流动；`pkg`（含 `pkg/httpmw` 中间件库）不得依赖业务服务、数据层或 Ent。`api`、`admin` 与 `common` 使用 Google Wire 生成组合根，Worker 使用 Wire 依赖装配。

- `internal/server` 仅创建 Gin engine、挂载中间件并调用路由注册；`api/router.go` 仅组织路径、路由组及中间件；`api/v1` 仅负责请求绑定、上下文读取与响应转换。
- `biz` 按模块定义 `XxxUsecase`，只依赖本服务 Repository；`repository` 按模块定义 `XxxRepository`，对外隐藏 Ent 并统一完成实体映射与错误分类；每层 `provider.go` 仅聚合 Wire ProviderSet。
- **模块化封装**：每个子系统按单一职责拆分为清晰的子包或独立单文件（如 `data/product/`、`pkg/messaging/`、`services/worker/{consumer,relay,purge}/`、`services/common/`），禁止巨石文件与历史空壳目录。
- **全量中文备注与模块介绍**：每个非空目录维护中文 `README.md`，每个手写 Go 包包含中文包注释，全仓库所有手写函数与方法必须紧邻声明提供有效中文职责备注，由 `check-business-comments.go` 与 `check-docs.mjs` 强制校验。

## 鉴权、产品上下文与单产品维护拦截

中间件必须严格单一职责分离：

1. `Authenticate`：仅解析 Bearer JWT、验证会话并写入 Principal。
2. `Authorize(permission)`：仅读取 Principal 并验证 `x-permission` 权限码。
3. `ResolveProduct`：仅读取请求头 `X-Product-Key`，校验产品存在且 `status == ready`，并将含整数 `ID` 的 `ProductContext` 写入上下文（服务内部、消息体、Outbox、连接池缓存一律使用整数 `productId`）。
4. `CheckProductMaintenance`：仅挂载在 `services/api` 业务路由组且紧跟 `ResolveProduct` 之后（连接产品子库之前），按 `product_id` 优先查询 Redis 共享缓存（维护中 30 秒、非维护空值 5 秒，写后主动失效；未配 Redis 时回退本地 3 秒内存缓存）；若该产品开启了维护通知则直接返回 `503 SERVICE_MAINTENANCE`。

挂载顺序与路由分组规范：
- Admin 公开路由（`registerPublicRoutes`）：`/health`、`/admin/v1/health`、`POST /admin/v1/auth/login`。
- Admin 平台主库必登路由（`registerPlatformAuthRoutes`）：`Authenticate → [Audit] → [Authorize]`（直接操作主库，不受维护模式拦截，写操作经 `auditAuth` 统一声明唯一权限码）。
- Admin 产品子库必登路由（`registerProductScopedAuthRoutes`）：`Authenticate → ResolveProduct → [Audit] → Authorize`。
- API 用户端路由：
  - 系统免产品公开（`registerSystemPublicRoutes`）：`/health`、`/api/v1/health`、`/api/v1/crypto/public-key`（免传 `X-Product-Key`）。
  - 产品无需授权（`registerPublicRoutes`）：`ResolveProduct → CheckProductMaintenance → InternalOnlyAuth → ResolveDevice → CryptoTransport`（完全忽略客户端残留 `Bearer` Token，仅校验显式 `sysKey` 黑名单与免加密标记）。
  - 产品可选授权（`registerOptionalAuthRoutes`）：`ResolveProduct → CheckProductMaintenance → OptionalUserAuth → ResolveDevice → CryptoTransport`。
  - 产品必须授权（`registerRequiredAuthRoutes`）：`ResolveProduct → CheckProductMaintenance → OptionalUserAuth → RequireUserAuth → ResolveDevice → CryptoTransport`（组级统一拦截未授权请求，先于传输层大包体解密）。
- Common 公共网关路由：按无状态外部信任边界拆分为 `registerHealthRoutes`（探活）、`registerPublicPageRoutes`（URL 票据收银台与 HMAC `state` OAuth 回跳桥）、`registerWebhookRoutes`（第三方支付/退款签名回调）。

## 运行进程

- `services/api/cmd/server`：用户 HTTP API，默认 `:8000`。
- `services/admin/cmd/server`：管理 HTTP API，默认 `:8001`（配套 `cmd/seed`、`cmd/migrate`、`cmd/outbox`）。
- `services/common/cmd/server`：跨产品轻量公共支付页（`GET /pay/:product_key/:order_no`）与第三方异步 Webhook 网关（`POST /webhooks/:provider/notify(/:account_code)`），默认 `:8002`。
- `services/worker/cmd/worker`：RabbitMQ 消费进程，同时承载主库 Outbox 补发程序（`relay`）、公共定时清理（`purge`）与订单履约/回调/三方退款对账自愈（`orderReconciler`）。
- `cmd/migrate`：显式 PostgreSQL Ent 迁移，支持 `--scope=master|products|all`、`--product=<key>`、`--source=default|override`。
- `cmd/outbox`：Outbox 运维工具，支持 `stats` / `requeue` / `purge`。

## 双库架构与产品连接池复用（ADR 0002）

PostgreSQL 是唯一关系数据库（驱动使用 `pgx/v5/stdlib`），Redis（统一经 `pkg/redisx` 封装）承担跨实例高频缓存（产品解析、单产品维护状态、热点产品用户）与核心高并发操作分布式锁，均由外部运维提供。

- **主库（`data/default`）**：存放后台管理员、RBAC、会话、审计日志、产品元数据 `products`、单产品维护通知 `maintenance_notices`（同 `product_id` 同时最多开启 1 条）、失败兜底 `outbox_events` 与平台消息幂等表 `processed_messages`。
- **产品子库（`data/product`）**：每个产品独立库 `prod_<product_key>`，共享一致的公共表结构（首批为 `users` 与 `processed_messages`）。
- **配置文件驱动独立实例**：`products` 表不存连接地址与密码；配置文件 `data.product.default` 为公共配置，`data.product.overrides.<product_key>` 按产品标识指定独立配置。建库账号 `provision_source` 仅配置给 Worker 与 migrate，且用完即关不入池。已建库成功过的产品（`last_migrated_at` 非空）只升级表结构，找不到库直接报错，绝不建空库。
- **连接池复用（`ProductDBManager`）**：按整数 `productId` 懒加载并缓存各产品库连接池（`singleflight` 防并发重复建池），配置 `max_open_conns`、`max_idle_conns`、`conn_max_idle_time`、`conn_max_lifetime` 与 `max_cached_pools` LRU 回收；产品停用时主动 `Evict`。

## 失败兜底 Outbox 与双队列消息拓扑（ADR 0003）

- **统一发布与失败兜底**：所有消息统一经 `messaging.Publisher` 在业务事务提交后直连发布并等待 publisher confirm；仅在发布失败或消费者投入重试队列失败时，自动写入主库唯一 `outbox_events`（以整数 `product_id` 关联，不扫描产品子库）。
- **补发与每周清理**：Worker 内置 `Relay` 通过两阶段短事务与 `FOR UPDATE SKIP LOCKED` 扫描主库 Outbox 补发并指数退避（超上限标 `dead` 并告警）；`PurgeScheduler` 每周一 03:00 经 `pg_try_advisory_lock(hashtext('outbox_purge'))` 互斥分批删除超过保留期的 `sent` 记录。
- **双共用队列拓扑**：单一 topic 交换机 `{prefix}.events`，分 `{prefix}.platform.worker`（绑定 `platform.#`，QoS 1，重试 TTL 60s）与 `{prefix}.product.worker`（绑定 `product.shared.#`，QoS 10，重试 TTL 30s，预留 `product.dedicated.<key>.#` 拆队列能力）。每个工作队列拥有独立 `.retry` 和 `.dead` 队列，均通过默认交换机 `""` 按队列名直达，避免重试二次广播。
- **幂等消费**：平台消息写主库 `processed_messages`；产品消息按 `productId` 连接对应产品库并在同库事务内完成业务处理与 `processed_messages` 幂等写入后 ACK。
