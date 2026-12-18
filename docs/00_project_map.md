# 项目全局目录架构与核心文件索引（AI 快速导航）

> **维护红线（必读）**：本文件是 AI 与开发者快速理解仓库全局结构的**唯一目录地图**。  
> 凡涉及以下变更，**必须在同一提交中同步更新本文件**：
> 1. 新增、删除、重命名或移动顶层目录、子包、服务、CLI 工具或前端模块；
> 2. 新增/调整数据库表（主库或产品子库）、共享常量模型（`server/model/`）、RabbitMQ 队列/事件类型或定时清理任务；
> 3. 修改分层依赖边界、核心中间件顺序、OpenAPI 契约位置或校验门禁脚本。

---

## 1. 仓库顶层结构

| 路径 | 职责说明 |
| --- | --- |
| `AGENTS.md` | AI 开发强制约束（分层、单文件职责、规模门禁、双库、MQ/Outbox、变更同步） |
| `OPS_DEVELOPMENT_RULES.md` | 工程开发规范与运维基线 |
| `Taskfile.yml` | 统一任务入口（`task validate`、`task server:check`、`task migration:run` 等） |
| `docs/` | 跨前后端全局文档（本架构地图、需求、接口、实施、测试与唯一更新日志 `CHANGELOG.md`） |
| `server/` | Go 后端 Monorepo（3 个常驻服务 + 3 个 CLI + 双库数据层 + 公共包 + 全量门禁/测试） |
| `frontend/` | Vue 3 + TypeScript 双应用物理隔离前端（`apps/admin` 管理后台、`apps/web` 用户端） |

---

## 2. 运行形态与核心技术架构

- **3 个常驻后端进程**：
  - `admin`（默认 `:8001`）：平台管理后台 API（RBAC、管理员/组、审计日志、产品管理、维护通知、产品用户管理、推广渠道与统计查询）。
  - `api`（默认 `:8000`）：C 端业务 API（用户注册/登录/个人资料、推广渠道闭环事件异步上报、批量只读查询）。
  - `worker`：公用多队列消费引擎（`-queue=platform|product|all`）+ Outbox 补发（`Relay`）+ 公共串行定时清理（`PurgeScheduler`）。
- **3 个运维 CLI**：
  - `server/cmd/migrate`：受控显式迁移主库（`--scope=master`）与产品子库（`--scope=products` / `all`）。
  - `server/cmd/seed`：幂等同步 RBAC 权限目录、根超级管理员及开发环境默认 `test` 产品（支持 `--root-only`）。
  - `server/cmd/outbox`：Outbox 状态统计（`stats`）与死信手工重投（`requeue`）。
- **基础设施**：
  - **PostgreSQL（双库架构）**：唯一主库（平台管理 + 产品元数据 + 维护通知 + Outbox）+ 每产品独立子库（由 `ProductDBManager` 按整数 `productId` 复用连接池）。
  - **Redis（统一经 `pkg/redisx`）**：高频查询缓存与分布式锁（读异常自动降级回源数据库；事件 UV 统计走数据库行锁，不强依赖 Redis）。
  - **RabbitMQ + 延迟交换机 + Outbox 兜底**：
    - 常规交换机 `{prefix}.events`（`topic`）+ 延迟交换机 `{prefix}.events.delayed`（`x-delayed-message` / `x-delayed-type: topic`）。
    - 双共用工作队列：`{prefix}.platform.worker`、`{prefix}.product.worker`，各自配备独立 `.retry`（TTL 队列）与 `.dead`（DLQ）。
    - 发布或重试投递失败自动写入主库 `outbox_events` 表，由 Worker `Relay` 指数退避补发。

### 分层依赖铁律（由 `check-import-boundaries.go` 自动阻断）

```text
cmd → internal/server → api/router → api/v1 → internal/biz → internal/repository → data / pkg
                                                                                      ↓
                                                                          server/model（零依赖底座）
```

- `server/model`：仅允许依赖 Go 标准库，所有层均可导入。
- `server/pkg`、`server/services/common`：禁止依赖 `data/*`、Ent 或任何业务服务。
- `server/services/worker/{consumer,relay,purge}`：禁止直接依赖 `data/*` 或 Ent，所有持久化通过 `internal/worker/adapter_*.go` 经窄接口注入。
- `frontend/apps/admin` 与 `frontend/apps/web`：完全物理隔离，严禁跨应用导入或手写 `fetch`/`axios`，只能调用各自私有的 `@project/api-client`。

---

## 3. 后端目录与核心文件索引（`server/`）

### 3.1 零依赖共享常量与枚举真源（`server/model/`）

| 文件 | 对应数据表 / 领域 | 核心内容 |
| --- | --- | --- |
| `server/model/admin.go` | `admins` | `AdminStatus*`（`0=停用, 1=启用, 2=已删除`）及校验/中英文映射 |
| `server/model/user.go` | `users`（产品库） | `UserStatus*`（`0=停用, 1=正常`）及校验/映射 |
| `server/model/product.go` | `products` | `ProductStatus*`（`0=停用, 1=待建库, 2=建库中, 3=已就绪, 4=失败`）、`ProductQueueMode*`、`ProductSchemaVersion = "2026.12.v4"` |
| `server/model/maintenance_notice.go` | `maintenance_notices` | `MaintenanceStatus*`（`0=关闭, 1=维护中`）及校验/映射 |
| `server/model/outbox_event.go` | `outbox_events` | `OutboxStatus*`（`1=待补发, 2=已发送, 3=死信`）、`OutboxSource*` |
| `server/model/source_event.go` | `sources` / `source_event_logs` / `source_daily_stats` | `DefaultSourceName = "default"`、`SourceEvent*`（`1~10`含`6=online, 8=order, 9=buy`）、`DeviceOs*`（`0~6`）及解析/映射 |
| `server/model/audit_log.go` | `admin_*_logs` | 审计与登录日志事件/结果常量 |

### 3.2 配置层（`server/conf/` & `server/deploy/configs/`）

| 文件 | 核心职责 |
| --- | --- |
| `server/conf/config.go` | 全局配置结构体加载（Server、Master DB、Redis、RabbitMQ、Analytics 时区与事件延迟、Worker Housekeeping 清理等） |
| `server/conf/product_config.go` | 多产品子库路由配置解析（`data.product.default` 与按 `product_key` 覆盖的 `overrides`） |
| `server/deploy/configs/config.example.yaml` | 标准配置模板（真实 `config.yaml` 已被 gitignore，严禁提交） |

### 3.3 数据访问层（`server/data/`）

| 目录 / 文件 | 核心职责 |
| --- | --- |
| `server/data/default/ent/schema/` | **主库 10 张 Ent Schema**：`admin`、`admin_group`、`admin_session`、`permission`、`admin_login_log`、`admin_operation_log`、`product`、`maintenance_notice`、`outbox_event`、`processed_message` |
| `server/data/default/data.go` & `premigrate.go` | 主库连接池初始化、受控 `Migrate()` 及存量 `varchar` 状态列转 `smallint` 幂等预迁移 |
| `server/data/default/*.go` & `operate/*.go` | 主库单表 DAO 与跨表事务操作（如管理员/组原子写、单产品维护通知互斥开启） |
| `server/data/product/ent/schema/` | **产品子库 5 张 Ent Schema**：`user`、`source`、`source_event_log`（含 `os` 与 `created_at` BRIN 索引）、`source_daily_stat`（`DATE` 分日）、`processed_message` |
| `server/data/product/manager.go` | `ProductDBManager`：按整数 `productId` 复用连接池、有界 LRU 与延迟关闭宽限期、跨进程停用感知 |
| `server/data/product/provisioner.go` & `premigrate.go` | 受控建库与表结构升级、幂等初始化 `default` 渠道、产品库 `stat_date`/`users.status` 预迁移 |
| `server/data/product/*.go` | 产品子库各表 DAO（`user.go`、`source.go`、`source_event_log.go`、`source_daily_stat.go`、`processed_message.go`） |
| `server/data/bridge/` | 桥接层：把 `data/default` 与 `data/product` 适配为 `pkg/messaging`、`services/common` 所需的窄接口 |

### 3.4 公共基础设施包（`server/pkg/`）

| 目录 / 核心文件 | 核心职责 |
| --- | --- |
| `server/pkg/app/http.go` | HTTP 服务生命周期与优雅停机封装 |
| `server/pkg/auth/jwt.go` | Admin JWT 与 Client `UserClaims`（携带 `uid`/`pid`/`dc`）签发与验签 |
| `server/pkg/httpx/` | 统一响应信封 `{ code, message, data, requestId }`、状态码映射与 Batch 子请求上下文 |
| `server/pkg/logging/logging.go` | 结构化 `slog` 日志配置与脱敏 |
| `server/pkg/messaging/` | RabbitMQ 拓扑（`topology.go`）、路由键（`routing.go`）、8 通道 Confirm 池与延迟交换机发布（`transport.go`）、统一发布与 Outbox 兜底（`publisher.go`）、事件信封（`event.go`） |
| `server/pkg/observability/metrics.go` | 内存/Prometheus 风格关键业务指标（发布、Outbox、消费、Token 无效计数等） |
| `server/pkg/redisx/` & `keys/` | Redis 客户端、带降级回源的缓存辅助、Lua 分布式锁及按业务域集中的 Key 构造器 |

### 3.5 服务公共中间件（`server/services/common/`）

| 文件 | 核心职责 |
| --- | --- |
| `product_context.go` | `ResolveProduct`：校验 `X-Product-Key` → 整数 `productId`（本地有界缓存 + Redis） |
| `maintenance.go` | `CheckProductMaintenance`：单产品维护开启时返回 `503 SERVICE_MAINTENANCE` 且不连产品库 |
| `user_auth.go` | `OptionalUserAuth`（公开接口容错解析 Token）与 `RequireUserAuth`（强制登录） |
| `device_context.go` | `ResolveDevice`：强制校验 `X-Device-Code`（有效 Token 覆盖之）并无阻塞解析 `X-Device-Os` |
| `middleware.go` & `health.go` | RequestID、访问日志、CORS、Recover 与健康检查 |
| `batch/` | 管理端与用户端通用的 `/batch/query` 并发子请求执行器（防递归、锁 `X-Product-Key`、复用已验权 Principal） |

### 3.6 三个常驻业务服务（`server/services/`）

| 服务 | 核心入口与目录 | 核心职责 |
| --- | --- | --- |
| **Admin** | `services/admin/cmd/server/{main.go,wire.go}`<br>`services/admin/api/{router.go,v1/*.go}`<br>`services/admin/internal/{biz,repository,server}/`<br>`services/admin/model/*.go` | 后台鉴权与 RBAC、管理员/组、操作与登录日志、产品管理与重触发建库、维护通知、产品用户管理、推广渠道 CRUD、日汇总与游标分页明细查询 |
| **API** | `services/api/cmd/server/{main.go,wire.go}`<br>`services/api/api/{router.go,v1/*.go}`<br>`services/api/internal/{biz,repository,server}/`<br>`services/api/model/model.go` | 用户端注册（`POST /api/v1/users`）、登录（`POST /api/v1/users/login`）、个人资料（`/users/me`、`/users/:id`）、渠道事件上报（`POST /api/v1/events/report`，支持按配置延迟投递） |
| **Worker** | `services/worker/cmd/worker/{main.go,wire.go}`<br>`services/worker/consumer/`（通用引擎）<br>`services/worker/consumer/handlers/`（单事件单文件）<br>`services/worker/relay/relay.go`（Outbox 补发）<br>`services/worker/purge/`（串行清理调度器）<br>`services/worker/internal/worker/`（装配与 5 个单领域适配器） | 消费 `product.provision_requested`、`product.user.registered`、`product.source.event_reported`（DB 行锁 PV/UV）；Relay 扫描补发 Outbox；PurgeScheduler 串行清理 Outbox/3 个月统计明细与汇总/审计日志（支持 `-run-once=housekeeping[:task]`） |

### 3.7 契约、测试与门禁（`server/third_party/` & `server/tests/`）

| 路径 | 核心职责 |
| --- | --- |
| `server/third_party/openapi/openapi.yaml` | **唯一 API 契约真源**（Admin + API 全部接口、Header 与整型状态/事件枚举） |
| `server/tests/unit/` | 后端单元测试（按单领域拆分：`admin_http`、`batch_query`、`housekeeping`、`messaging_routing`、`outbox`、`product_*`、`redisx`、`source_analytics`、`status_model`、`repository_mapping` 等） |
| `server/tests/contract/` | OpenAPI 与路由/错误信封契约测试 |
| `server/tests/validation/` | 全量自动门禁脚本（Go 格式、Ent 校验、PostgreSQL 架构、导入边界、全仓中文注释、代码规模与嵌套深度、OpenAPI 契约、Wire 校验、密钥扫描、目录 README、CHANGELOG、流程日志与性能文档、前端规模门禁） |

---

## 4. 前端目录与核心文件索引（`frontend/`）

### 4.1 管理后台（`frontend/apps/admin/`）

| 路径 | 核心职责 |
| --- | --- |
| `packages/api-client/` | Admin 私有 API Client（`generated.ts` 由 OpenAPI 自动生成，封装 `X-Product-Key`、`Authorization` 与统一 `ApiError`） |
| `src/shared/status.ts` | 管理员/产品/维护通知/产品用户的整型状态常量、中文名称与 Element Plus Tag 样式映射 |
| `src/navigation/` & `src/router/` | 路由清单、权限菜单与路由守卫 |
| `src/modules/auth/` | 登录页与会话 Store（`session.ts`） |
| `src/modules/system/` | 管理员管理（`AdminsPage.vue` + `useAdminsPage.ts`）、权限组管理（`GroupsPage.vue` + `useGroupsPage.ts`） |
| `src/modules/product/` | 产品管理（`ProductsPage.vue`）与顶部产品切换 Store（`product-store.ts`） |
| `src/modules/maintenance/` | 单产品维护通知管理（`MaintenanceNoticesPage.vue`） |
| `src/modules/product-user/` | 当前产品子库用户查询与启停（`ProductUsersPage.vue`） |
| `src/modules/source/` | 推广渠道管理（`SourcesPage.vue`）、事件统计与游标分页轨迹（`SourceAnalyticsPage.vue`）、事件/平台常量（`event-types.ts`） |
| `src/modules/audit/` | 操作日志与登录日志（`AuditLogList.vue` + `useAuditLogList.ts`） |

### 4.2 多子产品开发/测试联调沙盒（`frontend/apps/web/`，仅限 dev/test 环境）

| 路径 | 核心职责 |
| --- | --- |
| `packages/api-client/` | Web 私有 API Client（动态注入 `X-Product-Key`、`X-Device-Code`、`X-Device-Os` 与按产品隔离的 `Authorization`，并在 `503` 维护回调中透传目标 `productKey`） |
| `src/app/dev-gate.ts` & `AppRoot.vue` | **仅限 dev/test 环境访问门禁**（生产模式默认拦截渲染 403 提示页，不发起 API 请求；测试构建可用 `npm run build:test` 或 `VITE_ENABLE_DEV_WEB=true`）；同时承载支持一键切换健康子产品的单产品 `503` 维护遮罩 |
| `src/shared/product/` | 多子产品上下文与浏览器持久化缓存（`product-context.ts`、`useProductSwitcher.ts`）：按 `URL ?product_key → localStorage 缓存 → 默认 test` 解析；URL 接收一次合法 `product_key` 即缓存供后续所有页面直接使用，并按产品隔离登录 Token |
| `src/shared/device/` | PC / Mobile 响应式路由视图切换与设备检测 |
| `src/modules/home/` & `src/layouts/` | PC / Mobile 双套布局（顶栏含环境徽标与无刷新子产品切换器）与联调沙盒视图（服务健康、设备码换新、当前子产品用户注册/登录/个人资料与事件上报） |

---

## 5. 高频开发任务“改哪里”速查表

| 任务类型 | 必改核心位置 | 同步动作 |
| --- | --- | --- |
| **新增/修改状态或枚举值** | `server/model/<实体>.go` → `server/data/*/ent/schema/` → 服务 `model` 重导出 → `openapi.yaml` → `frontend/apps/admin/src/shared/status.ts` | 重新生成 Ent 与双端 `api-client`；存量列变类型须补 `premigrate.go` |
| **新增主库或产品库表** | `server/data/{default,product}/ent/schema/` → `data/{default,product}/<表>.go` → 产品库同步升 `ProductSchemaVersion` | `go generate ./data/*/ent`，更新本文件与 `CHANGELOG.md` |
| **新增后端 HTTP 接口** | `openapi.yaml` → `services/{admin,api}/model/` → `repository/` → `biz/` → `api/v1/` → `api/router.go` → `cmd/server/wire.go` | 重新生成 Wire 与前端 `api-client`；如涉权限码同步更新 `cmd/seed` |
| **新增异步 MQ 事件或延迟事件** | `server/pkg/messaging/{event,routing}.go` → 发布端调用 `Publisher.PublishWithOptions` / `PublishDelayed` → `services/worker/consumer/handlers/<事件>.go` → `internal/worker/application.go` 注册 | 如需按事件配置延迟，配在 `analytics.event_delays` 或对应业务配置 |
| **新增定时清理任务** | `services/worker/internal/worker/purge_*.go` 实现 `purge.Task` → `application.go` 注册到 `PurgeScheduler` → `conf/config.go` 增加启停/保留期字段 | 补充 `server/tests/unit/housekeeping_test.go` |
| **新增 Admin 管理页面** | `frontend/apps/admin/src/modules/<域>/` → `src/navigation/admin-route-manifest.ts` & `admin-navigation.ts` → `src/router/routes.ts` | 仅通过 `@project/api-client` 调接口；运行 `npm run format` |

---

## 6. 常用命令速查

```bash
# 全量前后端门禁、单测、契约、构建校验（提交前必跑）
task validate

# 仅跑后端静态门禁 + -race 单测与契约测试
task server:check
go -C server test -race -count=1 ./tests/unit/... ./tests/contract/...

# 显式数据库迁移（主库 + 所有产品子库）与幂等初始化
go -C server run ./cmd/migrate --scope=all --config deploy/configs/config.yaml
go -C server run ./cmd/seed --config deploy/configs/config.yaml

# 手动触发一次公共清理 / 查看 Outbox 状态
go -C server run ./services/worker/cmd/worker -config deploy/configs/config.yaml -run-once=housekeeping
go -C server run ./cmd/outbox stats --config deploy/configs/config.yaml

# OpenAPI 变更后重新生成双端前端 API Client
npm --prefix frontend/apps/admin run api:generate
npm --prefix frontend/apps/web run api:generate
```
