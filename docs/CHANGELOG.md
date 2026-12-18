# 核心业务更新日志

本文件是项目唯一的核心业务更新日志。新增条目必须按日期倒序放在最前方，并使用规定标题和完整字段。

## [2026-12-18] Web 联调沙盒重构 — 仅限 dev/test 访问、默认 test 与 URL product_key 浏览器缓存无缝切换

- 需求/业务域编号：FE-ARCH-001、MULTI-PRODUCT-001。
- 变更范围：
  1. 私有客户端动态产品路由（`frontend/apps/web/packages/api-client/src/{types,transport}.ts`）：新增 `getProductKey?: () => string | undefined` 与单次请求 `productKey` 覆盖，每次业务请求实时注入当前 `X-Product-Key`；`503 SERVICE_MAINTENANCE` 回调透传触发维护态的目标 `productKey`。
  2. Dev/Test 环境门禁与多产品浏览器缓存（`frontend/apps/web/src/app/{dev-gate,api,AppRoot}.ts|vue`、`src/shared/product/{product-context,useProductSwitcher}.ts`、`src/router/index.ts`、`package.json`）：仅在 `dev`/`test` 或 `VITE_ENABLE_DEV_WEB=true`（新增 `build:test`）下放行访问，生产构建默认根级拦截；按 `URL ?product_key → localStorage('project_web_product_key') → 默认 test` 解析，URL 只要接收一次合法 `product_key` 即写入浏览器缓存供后续不同页面直接使用；按 `product_key` 独立隔离客户端 JWT Token，切换子产品自动解除旧产品 `503` 维护遮罩。
  3. PC / Mobile 双端联调沙盒界面（`src/layouts/{pc,mobile}/`、`src/modules/home/{shared/sandbox.ts,pc/HomePcView.vue,mobile/HomeMobileView.vue}`）：顶栏集成环境徽标与无刷新子产品切换器（支持最近切换快捷标签与一键回 `test`）；首页提供健康检查、请求头上下文与 `X-Device-Code` 一键换新、当前子产品用户注册/登录/`/users/me` 及推广事件（`1~10`）上报联调。
  4. 文档与架构地图同步：更新 `README.md`、`docs/00_project_map.md`、`docs/01_requirements.md`、`frontend/apps/web/README.md`、`frontend/docs/01-frontend-requirements.md` 与 `frontend/docs/02-interface-contract.md`。
- API/数据/权限/消息影响：零后端 API、数据库、权限或消息队列变更，仅重构 Web 联调前端。
- 验证：已补充 `dev-gate-and-product.spec.ts` 并更新 `api-client.spec.ts`、`home-views.spec.ts`，通过全量 `task validate`（退出码 0）。
- 流程日志与性能影响：无后端改动，前端无新增外部运行时依赖。
- 风险和回滚：生产环境构建默认被 `AppRoot.vue` 门禁阻断，如需在独立测试服部署请使用 `npm run build:test` 或设置 `VITE_ENABLE_DEV_WEB=true`。

## [2026-12-18] 实体状态全量整型化与统一 Model 常量收口

- 需求/业务域编号：ARCH-STATUS-001。
- 变更范围：
  1. 零依赖共享常量目录（`server/model/`）：新增 `admin.go`、`user.go`、`product.go`、`maintenance_notice.go`、`outbox_event.go`、`source_event.go`、`audit_log.go` 与 `README.md`，集中维护全仓实体状态整型常量、合法性校验与中英文名称映射，同时统一收口 `ProductSchemaVersion = "2026.12.v4"`、`DefaultSourceName = "default"` 及路由/审计常量；在 `server/tests/validation/check-import-boundaries.go` 中强制约束 `project.com/model` 仅允许依赖 Go 标准库。
  2. 双 Ent Schema 与无损幂等预迁移（`server/data/default/`、`server/data/product/`）：将主库 `admins.status`（`0=停用, 1=启用, 2=已删除`）、`products.status`（`0=停用, 1=待建库, 2=建库中, 3=已就绪, 4=建库失败`）、`maintenance_notices.status`（`0=关闭, 1=维护中`）、`outbox_events.status`（`1=待补发, 2=已发送, 3=死信`）及产品子库 `users.status`（`0=停用, 1=正常`）统一改为 PostgreSQL `smallint` / Go `int`；新增 `server/data/default/premigrate.go` 并扩展 `server/data/product/premigrate.go`，在 Ent 迁移前按事务自动将存量 `varchar` 状态列无损转换为 `smallint`（已为整数类型时安全跳过，支持重复执行）。
  3. 后端分层与服务模型统一（`server/pkg/messaging/`、`server/services/common/`、`server/services/admin/`、`server/services/api/`、`server/services/worker/`、`server/cmd/seed/`）：全链路改用 `int` 状态字段与对应 `model` 包常量（`services/admin/model` 与 `services/api/model` 重导出对应领域状态常量便于本服务统一调用）；列表接口 `?status=` 统一解析为 `*int` 并在 `0` 值筛选下精确生效。
  4. OpenAPI 契约与双端前端适配（`server/third_party/openapi/openapi.yaml`、`frontend/apps/admin/`、`frontend/apps/web/`）：将 `AdminStatus`、`ProductStatus`、`MaintenanceStatus`、`ProductUserStatus` 契约类型更新为 `integer` 枚举并重新生成双端私有 `@project/api-client`；Admin 前端新增 `src/shared/status.ts` 集中维护数值状态常量与 Tag 样式/中文展示映射，更新管理员、产品、维护通知与产品用户页面及前端单测，修复筛选状态 `0`（停用）被 falsy 误过滤问题。
- API/数据/权限/消息影响：OpenAPI 中 4 个状态枚举由字符串变更为整数（破坏性变更，需前后端同步发布）；主库 4 张表与产品子库 `users` 表的 `status` 列升级为 `smallint`（产品子库 `ProductSchemaVersion` 升级至 `2026.12.v4`）；RBAC 权限码与 RabbitMQ 路由无变更。
- 验证：已通过全量 `task validate`（退出码 0），并完成本地真实 PostgreSQL 两次幂等迁移（`cmd/migrate --scope=all`）及三进程（`admin`/`api`/`worker`）端到端实测。
- 流程日志与性能影响：状态列由变长 `varchar` 改为定长 2 字节 `smallint`，减小索引与行宽占用；无新增外部依赖或慢查询风险。
- 风险和回滚：属于 API 契约破坏性变更，须前后端同步升级；发布前建议对数据库做常规快照备份。

## [2026-12-18] 第二轮架构复查完整修复 — 鉴权/设备中间件解耦、DB 行锁 UV、设备平台 os、游标分页与统一清理/CLI/Wire

- 需求/业务域编号：ARCH-REVIEW-002、ANALYTICS-001。
- 变更范围：
  1. 鉴权与设备中间件解耦及客户端登录（`server/services/common/user_auth.go`、`device_context.go`、`server/pkg/messaging/device_os.go`、`server/services/api/`）：拆分为 `OptionalUserAuth`（公开路由忽略过期/非法 Token 并记 `client_token_invalid_total` 指标，跨产品返回 401）、`RequireUserAuth`（强制登录）与 `ResolveDevice`（校验 `X-Device-Code` 并无阻塞解析 `X-Device-Os` 整数枚举 `0~6`）；新增 `POST /api/v1/users/login` 与 `GET /api/v1/users/me`，`GET /api/v1/users/:id` 改为必须登录且仅本人可查；修复 `EventUsecase.Report` 在 `publisher == nil` 时静默返回 202 的问题。
  2. 统计数据层与明细游标分页（`server/data/product/`、`server/conf/config.go`、`server/services/admin/`）：产品库 Schema 升级至 `2026.12.v3`，新增 `source_event_logs.os`（`smallint`，日汇总表不加 os）、`created_at` BRIN 索引（消除 3 个月清理末批全表扫描）与 `premigrate.go` 幂等将 `source_daily_stats.stat_date` 转为 PostgreSQL `DATE`；新增 `analytics.timezone`（默认 `Asia/Shanghai`）并在门禁中禁止生产代码直接使用 `time.Local`；`/admin/v1/source-events` 改为无 `COUNT(*)` 游标分页（`cursor`/`limit`/`os` → `items`/`nextCursor`/`hasMore`）并限制无设备码时最大 31 天跨度；移除 `ListSources` 读接口中的 `EnsureDefault` 写副作用。
  3. 统计规则上移与去掉 Redis UV 锁（`server/services/worker/consumer/handlers/source_event_rules.go`、`source_event.go`、`adapter_source_event.go`、`server/pkg/redisx/keys/source.go`）：将渠道白名单归一与统计日切分上移至 Handler 层；删除 `LockSourceEventUV` Redis 锁，在产品子库单事务内按「幂等 → 行锁 PV+1 → 明细判重 → 写明细(含os) → 新设备 UV+1」顺序执行，统计链路不再强依赖 Redis。
  4. 统一公共清理服务、CLI 合并与 Worker Wire 化（`server/services/worker/purge/`、`cmd/worker/wire.go`、`server/cmd/seed/main.go`、`server/cmd/outbox/main.go`、`Taskfile.yml`）：新增独立 `worker.housekeeping` 配置（兼容旧 `outbox.purge`，支持按日调度与各任务独立启停、统一 `errors.Join`）；将管理员审计日志清理并入公共清理服务，删除 `services/admin/cmd/purge-logs` 与 `services/admin/cmd/bootstrap`；`cmd/seed` 支持 `--root-only` 并在非开发环境强制 12 位以上密码；`cmd/worker` 支持 `-run-once=housekeeping[:task]` 并完成 Google Wire 装配；移除 `cmd/outbox` 对 `services/worker/purge` 的反向依赖。
  5. 模型与测试拆分及双端前端同步（`server/services/admin/model/`、`server/tests/unit/`、`server/third_party/openapi/openapi.yaml`、`frontend/apps/admin`、`frontend/apps/web`）：将 `admin/model/model.go` 拆分为 8 个单业务域文件，`multi_product_test.go` 拆分为 5 个单领域测试文件；同步 OpenAPI 契约、重新生成双端私有 `@project/api-client`（Web 端自动注入 `X-Device-Os` 并新增 `loginUser`/`getCurrentUser`；Admin 端「事件统计与设备轨迹」支持 `os` 筛选/列与游标“加载更多”）；新增 ADR 0004。
  6. 通用 RabbitMQ 延迟消息封装（`server/pkg/messaging/`、`server/conf/config.go`、`server/services/api/internal/biz/event.go`）：新增 `rabbitmq.delayed_exchange_enabled` 开关与独立延迟交换机 `{prefix}.events.delayed`（`x-delayed-message` / `x-delayed-type: topic`），`declareTopology` 自动为 `AllQueues()` 中全部队列同步绑定；在 `Publisher` 封装通用 `EventPublisher`、`PublishOptions`、`PublishWithOptions` 与 `PublishDelayed`（写入 `int64` 毫秒 `x-delay`、限制最大 24h、失败兜底 Outbox 并修正 `decodeHeadersJSON` 还原 `int64`、消费重试清除 `x-delay`）；新增 `analytics.event_delays` 支持 `online` 等事件按配置延迟投递（如 `60s`）。
- API/数据/权限/消息影响：OpenAPI 新增 `POST /api/v1/users/login`、`GET /api/v1/users/me` 与 `X-Device-Os` 请求头，`/admin/v1/source-events` 变更为游标分页并增加 `os`；产品子库表结构升级至 `2026.12.v3`（含幂等预迁移）；历史明细数据的 `os` 均为 `0=unknown`。
- 验证：已通过全量 `task validate`（含前后端格式、Lint、类型、OpenAPI 零漂移、隔离、单测、生产构建与 Go 全量静态/注释/规模/导入边界/Wire/流程日志/性能门禁，以及 `-race` 单元与契约测试），并在本地真实 PostgreSQL + RabbitMQ 环境中完成迁移、停用 Redis 并发压测 UV、过期 Token 上报、登录 Token 覆盖设备码、BRIN 索引执行计划及游标分页实测验证。
- 流程日志与性能影响：统计消费不再依赖 Redis 锁，单热点行锁超过 100ms 输出 `source_event.tx.slow` 告警；事件明细查询消除亿级表 `COUNT(*)` 与深度 `OFFSET`；3 个月清理配合 BRIN 索引避免末批全扫。
- 风险和回滚：`/admin/v1/source-events` 分页契约为破坏性变更，需前后端同步发布；代码回退不影响已创建的 BRIN 索引与 `os` 默认值列。

## [2026-12-17] 性能优化与公共清理服务 — 并发 UV Redis 分布式锁、MQ 发布通道池、日志修正与 3 个月数据串行清理

- 需求/业务域编号：ANALYTICS-001、PERF-001。
- 变更范围：
  1. 并发 UV 精确一致性（`server/pkg/redisx/keys/source.go`、`server/services/worker/internal/worker/adapter_source_event.go`、`application.go`）：新增 `LockSourceEventUV` Redis 分布式锁 Key，并在 `RecordSourceEventIdempotent` 事务外层通过 `redisx.Locker.WithLock`（`TTL 10s`、`WaitTimeout 5s`、`RetryInterval 20ms` + Lua 原子解锁）串行化同日同渠道同事件同设备的 UV 判重与事务提交，彻底消除多 Worker 并发消费在 `READ COMMITTED` 下重复计入 UV 的问题。
  2. RabbitMQ 高并发发布通道池（`server/pkg/messaging/transport.go`）：将原先单加锁共享发布 Channel 改造为 8 通道有界 Confirm Channel 池（支持按上下文借还、异常通道自动关闭并懒重建、退出时统一回收），消除高并发上报时的串行 Confirm 排队瓶颈。
  3. 日志规范修正（`server/services/common/middleware.go`、`server/services/worker/cmd/worker/main.go`）：移除 HTTP 访问日志中重复写入的 `"service"` 字段；在 Worker 入口将 `loaded.Server.Service` 覆写为 `"worker"`。
  4. 公共串行定时清理服务与 3 个月历史数据保留（`server/services/worker/purge/scheduler.go`、`outbox_task.go`、`server/services/worker/internal/worker/purge_tasks.go`、`server/data/product/source_event_log.go`、`server/data/product/source_daily_stat.go`）：将 `purge.Scheduler` 升级为纯 `Task` 列表驱动的公共清理服务（内置 `outboxPurgeTask`），支持通过 `AddTask` 注册扩展任务并在同一个 PostgreSQL 咨询锁内严格串行执行；新增 `product_source_analytics_3m` 任务，串行遍历所有已就绪产品子库并按每批 1000 条循环清理超过 3 个月的 `source_event_logs` 与 `source_daily_stats`。
  5. Worker 单一文件职责架构重构（`server/services/worker/`、`server/tests/validation/check-import-boundaries.go`）：将通用消费引擎（`consumer/`）与业务事件处理器（`consumer/handlers/`，单事件单文件）解耦；将 313 行单体 `adapters.go` 按单一业务域拆分为 `adapter_product_db.go`、`adapter_provision.go`、`adapter_user_event.go`、`adapter_source_event.go`、`adapter_outbox.go` 5 个高内聚文件。
- API/数据/权限/消息影响：OpenAPI 契约、数据库表结构（零迁移）、RBAC 权限码与前端双应用均无破坏性变更。
- 验证：已通过全部后端门禁（`docs:check`、`server:check`、`wire:check`、`flow:check`、`perf:check`）与 `go -C server test -race -count=1 ./tests/unit/... ./tests/contract/...`；已完成本地真实 PostgreSQL + Redis + RabbitMQ + 三进程实测复验（40 并发消费严格等于 `PV=40, UV=10`；40 并发上报总耗时由 `153ms` 降至 `69ms`、最大尾部延迟由 `142ms` 降至 `68ms` 且零 `>100ms` 慢请求；公共串行清理服务精确清理 4 个月前 `source_event_logs` 与 `source_daily_stats` 并保留当日数据）。本次未改动前端代码，前端构建与单测沿用上一轮 `task validate` 通过结果。
- 流程日志与性能影响：高并发事件上报不再受单 AMQP Channel 互斥锁阻塞；`redisx.Locker`（`LockSourceEventUV`）仅对同日同渠道同事件同设备瞬时并发加锁并在事务结束后 Lua 原子释放；公共清理服务按每批 1000 条 + 50ms 间歇串行清理，避免大事务锁表。
- 风险和回滚：所有改动均向后兼容且无表结构变更，如需回退直接恢复代码即可。

## [2026-12-17] 推广统计闭环 — 渠道白名单统计、全局设备码上下文与 Worker 公用单队列消费

- 需求/业务域编号：ANALYTICS-001、MULTI-PRODUCT-001。
- 变更范围：
  1. 产品子库数据模型（`server/data/product/ent/schema/`）：新增 `sources`（仅 `id`/`name`/`created_at`，无 `is_default`，按 `name == "default"` 识别保护）、`source_event_logs`（`id`/`source_id`/`event_type` int/`device_code`/`created_at`/`updated_at`）与 `source_daily_stats`（`stat_date`/`source_id`/`event_type` int/`total_count`/`unique_device_count`），启用 Ent `sql/upsert` 实现 PostgreSQL 原生 `ON CONFLICT` 原子日汇总累加；`Provisioner` 建库迁移自动幂等初始化 `default` 默认渠道。
  2. 全局设备码上下文与用户 JWT（`server/pkg/auth/jwt.go`、`server/services/common/device_context.go`）：新增 `UserClaims`（携带 `uid`/`pid`/`dc`）与 `ResolveDevice` 中间件，挂载于所有用户端 `/api/v1/*` 业务接口（`ResolveProduct → CheckProductMaintenance → ResolveDevice`），强制校验 `X-Device-Code` 请求头，且在存在有效客户端登录 Bearer Token 时自动用 Token 内 `deviceCode` 覆盖 Header 值；同步在 CORS 与 Batch 子请求中透传 `X-Device-Code`。
  3. 公用消费处理器与 CLI 单队列启动（`server/services/worker`、`server/pkg/messaging/topology.go`）：收敛为单一公用 `Registry` 与公用 `QueueConsumer`（按 `event.ProductID` 自动区分主库与产品子库同事务幂等），`cmd/worker` 支持 `-queue=platform|product|all`、`-concurrency`、`-auxiliary` 参数按需启动单队列消费；新增 `SourceEventReportedHandler` 完成未知渠道归入 `default`、设备明细落盘与每日 PV/UV 汇总累加。
  4. 接口契约与服务端（`openapi.yaml`、`services/api`、`services/admin`）：新增客户端 `POST /api/v1/events/report`（支持 1~10 整数事件枚举，含 `8=order` 订单事件与 `9=buy` 购买事件）及管理端 5 个产品域接口（`/admin/v1/sources` 增查删、`/admin/v1/source-stats/daily` 日汇总、`/admin/v1/source-events` 设备事件明细），新增 4 个 RBAC 权限码（`product.source.*`、`product.analytics.read`）并重新生成 Wire 注入器。
  5. 双端前端改造：`frontend/apps/web` 重新生成私有 `@project/api-client`，自动生成并注入 `X-Device-Code` 请求头及 `reportEvent` 接口；`frontend/apps/admin` 重新生成私有 `@project/api-client` 并新增「推广渠道」与「事件统计与设备轨迹」两个后台管理页面。
- API/数据/权限/消息影响：OpenAPI 新增 6 个接口与全局 `X-Device-Code` Header 声明；产品子库新增 3 张表（`ProductSchemaVersion` 升级至 `2026.12.v2`）；新增 4 个 RBAC 权限码；新增 `product.source.event_reported` 产品业务消息。
- 验证：已通过全量 `task validate` 门禁（Go 格式、`go vet`、Ent/PostgreSQL/Provider/导入边界/全量中文注释/代码规模/契约/密钥/Wire 校验、全量 Go 单元测试与契约测试、流程日志与性能文档校验，以及 Admin 与 Web 独立格式/Lint/类型/OpenAPI 零漂移/隔离/单测/生产构建，退出码 0）。外部 PostgreSQL / RabbitMQ 真实集成测试（`RUN_INTEGRATION=1`）因当前环境无外部依赖实例而跳过。
- 流程日志与性能影响：客户端上报接口异步投递 RabbitMQ（故障走主库 Outbox），不阻塞客户端；Worker 经 Redis 缓存（TTL 60s）解析渠道白名单，同产品子库事务内通过 `ON CONFLICT` 原子累加日汇总，避免锁竞争与跨产品大表膨胀。
- 风险和回滚：所有用户端 `/api/v1/*` 业务接口（健康检查除外）现均要求携带 `X-Device-Code`（或含 `dc` 的登录 Token）；如需回滚直接恢复代码即可，产品子库新增表不影响既有用户表运行。

## [2026-12-17] 架构加固 — 连接池延迟淘汰、跨进程停用感知、Outbox 租约归属与本地缓存有界化

- 需求/业务域编号：ARCH-HARDEN-001、MULTI-PRODUCT-001。
- 变更范围：
  1. `server/data/product/manager.go`：将连接池 LRU 淘汰与主动 `Evict` 从同步立即 `Close()` 改为默认 30 秒宽限期延迟关闭（支持 `SetEvictGrace` 配置，`Close()` 进程退出时立即回收），避免切断在途请求或事务；在 `Get()` 命中本地连接池缓存时复用 `getMeta` 校验产品状态，产品停用或删除时自动移除并延迟关闭本地连接池，使 Worker 等进程也能跨实例及时感知停用。
  2. `server/data/default/outbox_event.go`：将 Outbox 补发领取租约从固定 30 秒调整为按批次条数计算的微秒对齐动态租约（60 秒～5 分钟，新增 `CalculateOutboxLease`）；发送每条记录前若剩余租约不足 15 秒则提前中止本批剩余记录；回写 `sent`/`pending`/`dead` 时附加 `WHERE status = 'pending' AND next_retry_at = $leaseUntil` 乐观锁条件，防止多 Worker 超时抢占与状态覆盖。
  3. `server/services/common/product_context.go`：将未配置 Redis 时的本地回退缓存重构为有界 LRU（默认容量上限 1024，支持 `SetMaxLocalCache` 与 `LocalCacheCount`），命中过期项即时清理、写入时自动淘汰过期项及队尾最久未用项，防止海量随机不存在 `X-Product-Key` 探测导致内存无限增长。
  4. `server/pkg/messaging/publisher.go`、`server/data/bridge/outbox.go`、`server/services/worker/internal/worker/application.go`：为 `Publisher` 增加 `SetPrefix` 动态注入 `rabbitmq.prefix`，修复启动期 RabbitMQ 不可用时兜底 Outbox 交换机名硬编码为 `"project.events"` 的问题。
  5. `server/services/common/maintenance.go` 与 `server/services/common/batch/executor.go`：将维护拦截 Redis 非维护空值缓存 `NullTTL` 由 30 秒收敛为 5 秒并同步修正架构文档；移除聚合查询生产代码对 `net/http/httptest` 的依赖，替换为轻量内部 `subResponseRecorder`。
  6. 测试、文档与仓库清理：在 `server/tests/unit/multi_product_test.go` 新增 3 组单元测试与自定义前缀兜底断言；将 ADR 0001 状态修订为 `Superseded`；同步更新 `OPS_DEVELOPMENT_RULES.md`、`server/docs/architecture.md`、ADR 0002/0003 与 `server/docs/06-performance-analysis.md`；清理根目录误生成的 `NUL` 保留文件。
- API/数据/权限/消息影响：OpenAPI 契约、数据库表结构（零迁移）、RBAC 权限码、前端双应用与 RabbitMQ 拓扑均无变更。
- 验证：已通过全量 `task validate` 门禁（Go 格式、`go vet`、Ent/PostgreSQL/Provider/导入边界/全量中文注释/代码规模/契约/密钥校验、Wire 校验、全量 Go 单元测试、流程日志与性能文档校验，以及 Admin 与 Web 独立检查、测试与生产构建，退出码 0）。外部 PostgreSQL / RabbitMQ 真实集成测试（`RUN_INTEGRATION=1`）因当前环境无外部依赖实例而跳过。
- 流程日志与性能影响：不改变既有结构化 JSON 日志字段与指标；连接池命中状态校验复用已有 Redis/本地元数据缓存，Outbox 租约 CAS 不增加额外 SQL 往返，本地产品解析缓存时间复杂度保持 $O(1)$ 且内存占用有界。
- 风险和回滚：延迟关闭宽限期内旧连接池最多多保留 30 秒（受 `conn_max_idle_time` 约束且进程退出时立即回收）；如需回退只需恢复本次改动代码，无数据库或配置回滚成本。

## [2026-12-17] 数据基础设施 — 关系数据库由 MySQL 切换为 PostgreSQL

- 需求/业务域编号：MULTI-PRODUCT-001、DB-PG-001。
- 变更范围：
  1. 依赖与配置：`server/go.mod` 移除 `github.com/go-sql-driver/mysql`，引入 `github.com/jackc/pgx/v5 v5.7.2`（经 `pgx/v5/stdlib` 与 Ent `dialect.Postgres` 集成）；更新 `server/conf/product_config.go` 的 `SanitizeDSN` 支持标准 `postgres://` URL 脱敏，并更新 `server/deploy/configs/config.example.yaml` 为 PostgreSQL 连接串模板。
  2. 主库数据层：`server/data/default/data.go` 切换为 `pgx` + `dialect.Postgres`；`server/data/default/outbox_event.go` 全面切换为 PostgreSQL `$1/$2` 占位符、`FOR UPDATE SKIP LOCKED`、子查询分批删除（`DELETE ... WHERE id IN (SELECT ... LIMIT $2)`）以及 `pg_try_advisory_lock`/`pg_advisory_unlock` 会话级咨询锁。
  3. 产品子库数据层：`server/data/product/manager.go`、`provisioner.go`、`inspector.go` 切换为 `pgx/v5/stdlib`；受控建库改用 `pg_database` 检查、`CREATE DATABASE "<db>" ENCODING 'UTF8'`（忽略并发 `42P04` 错误）与 `pg_try_advisory_lock` 建库锁，启动自检改查 `pg_database`。
  4. 门禁与文档：将 `check-mysql-architecture.mjs` 替换为 `check-postgres-architecture.mjs` 并接入 `Taskfile.yml`，同步更新单元测试、集成测试说明、`AGENTS.md`、`OPS_DEVELOPMENT_RULES.md`、`server/docs/architecture.md` 及 ADR 0002/0003。
  5. 默认数据幂等迁移：将全系统权限目录抽离至 `server/services/admin/model/permissions.go` 作为单一真相源，新增 `operate.AdminOperateProvider.EnsureDefaultAdminAndPermissions` 与独立命令 `server/cmd/seed`（接入 `Taskfile.yml` 的 `task seed:run`），支持幂等同步全部权限码、刷新 `root` 组、初始化默认超级管理员（已存在时不覆盖密码）及默认产品 `test`（含自动建库 `prod_test` 与公共表迁移）。
  6. 统一数据库前缀与 Redis 接入：新增 `data.db_prefix`（默认 `project_`，主库 `project_master`、子产品库 `project_<key>`）；新增 `server/pkg/redisx` 封装（客户端、防穿透/防击穿/防雪崩泛型缓存 `GetOrLoad`、Lua 原子解锁 + Watchdog 续期分布式锁与集中 Key 中心），接入产品解析、`ProductDBManager`、单产品维护拦截与产品用户高频缓存，接入创建产品/重触发建库/维护通知启停/用户注册/Worker 建库分布式锁，并在 `check-import-boundaries.go` 禁止业务层绕过 `pkg/redisx` 直连 `go-redis`。
  7. 通用聚合查询接口（Batch Query）：新增 `server/services/common/batch` 进程内只读聚合查询执行引擎（支持单次最多 10 个子路由、5 并发、3s 独立超时、Panic 隔离、防递归套娃与前缀白名单）；分别挂载 `POST /api/v1/batch/query` 与 `POST /admin/v1/batch/query`，同步更新 OpenAPI 契约与 Admin/Web 双应用私有 `@project/api-client`（`batchQuery` 方法）。
- API/数据/权限/消息影响：OpenAPI 契约、HTTP 响应信封、RBAC 权限码、前端双应用与 RabbitMQ 拓扑零变更；主库与产品子库 Ent schema 定义保持不变，切换后由外部 PostgreSQL 实例承载。
- 验证：已通过全部 5 个后端进程编译、`go -C server vet ./...`、`go -C server test ./...` 及全部 18 项前后端静态/AST/契约/安全/规模门禁（含新 `check-postgres-architecture.mjs`）。外部 PostgreSQL / RabbitMQ 真实集成测试（`RUN_INTEGRATION=1`）因当前环境未提供运行中的外部实例而跳过，须在具备外部依赖的测试环境补测。
- 流程日志与性能影响：保持原有结构化 JSON 日志字段与指标语义不变；`ProductDBManager` 继续按整数 `productId` 复用连接池并支持 `overrides` 独立实例与 LRU 淘汰；PostgreSQL 咨询锁沿用连接复用机制，不增加额外握手。
- 风险和回滚：PostgreSQL 为多进程连接模型，多产品部署时需按实例核算 `max_open_conns` 与 `max_cached_pools`；如需回退 MySQL，恢复本次切换前提交并切回对应 DSN 配置即可。

## [2026-12-16] 多产品分库架构 — 主库与按产品独立分库、失败兜底 Outbox、单产品维护通知与 AI 规范固化

- 需求/业务域编号：MULTI-PRODUCT-001、ADMIN-001、FE-ARCH-001。
- 变更范围：
  1. 固化 AI 核心开发规范至 `AGENTS.md`、`OPS_DEVELOPMENT_RULES.md`，新增 ADR 0002（主库与按产品分库、配置文件 `overrides` 独立实例、单产品唯一维护通知）与 ADR 0003（主库失败兜底 Outbox、每周定时清理、双队列 `platform`/`product` 及 `shared`/`dedicated` 路由拓扑），并清理 12 个历史废弃空壳目录。
  2. 主库（`server/data/default`）新增 `products`、`maintenance_notices`、`outbox_events` 模型与表级 Provider；新增第二套产品子库数据层（`server/data/product`），含 `users` 与 `processed_messages` 模型、按整数 `productId` 复用的 `ProductDBManager`（含 `singleflight`、空闲超时与 LRU 回收）、受控 `Provisioner`（含 MySQL 命名锁与已建库防建空库保护）、启动期库位置自检与多库范围迁移命令 `cmd/migrate`。
  3. 重构 `pkg/messaging` 双队列直达拓扑（修复重试二次广播）与统一失败兜底入口 `Publisher`，新增 Worker `relay` 补发、`purge` 每周一 03:00 互斥清理、`ProductProvisionHandler`、`UserRegisteredHandler` 与 `cmd/outbox` 运维工具。
  4. 新增 `services/common` 独立中间件 `ResolveProduct`（`X-Product-Key` 转整数 `productId`）与 `CheckProductMaintenance`（单产品 3s 内存缓存拦截返回 `503 SERVICE_MAINTENANCE`）；补全 `admin` 产品管理/维护通知/产品用户模块与 `api` 用户端注册/查询链路。
  5. 双端私有 `@project/api-client` 按 OpenAPI `0.3.0` 重新生成并支持自动注入 `X-Product-Key`；Admin 新增顶栏产品切换器、产品管理页（3s 建库状态轮询）、单产品维护通知页与产品用户页；Web 接入 `VITE_PRODUCT_KEY` 与 `503 SERVICE_MAINTENANCE` 统一维护公告页。
  6. 服务端深度优化：修复 CORS 白名单放行 `X-Product-Key`、访问日志补全 `product_id` 字段；将主库 Outbox 领取重构为两阶段短事务（30s 租约释放行锁后再进行 RabbitMQ 网络发送）；`Provisioner.WithLock` 复用同一 MySQL 连接避免重复建连；统一单产品维护通知事务到 `data/default/operate/maintenance_notice.go`；抽离 `data/bridge`（零 HTTP 依赖）与 `data/bridge/httpbridge` 消除跨服务重复适配代码；清理未使用的历史配置段与 `server/templates`；升级 `check-business-comments.go` 为全 `server/` 目录手写包级+函数级中文注释门禁。
  7. 代码规模与复杂度治理：在 `AGENTS.md` 与 `OPS_DEVELOPMENT_RULES.md` 固化 Go 单文件 ≤ 700 行（坚持单文件独立业务原则）、Vue 单文件 ≤ 1000 行的前后端 6 维量化红线与反杂物桶约束；新增 `check-code-limits.go` 与 `check-frontend-limits.mjs` 并接入 `Taskfile.yml`；将后端 6 组超标多参数函数（`AuditLogUsecase.Record`、`MaintenanceNotice` 写方法、`PublishRawConfirmed`、`fallbackToOutbox`、`admin/api.RegisterRoutes`）收敛为显式结构体入参。
- API/数据/权限/消息影响：OpenAPI 升级至 `0.3.0`（新增 15 个接口、`X-Product-Key` 必传 Header、`201`/`202`/`503` 响应与完整状态码/错误码规范）；主库新增 3 张表、产品子库新增 2 张公共表；新增 `system.product.*`、`system.maintenance.*`、`product.user.*` 权限码；RabbitMQ 前缀规整为 `project` 并启用 `platform` / `product` 独立重试/死信直达拓扑。
- 验证：已通过全部 5 个后端进程编译、Wire 生成、`go -C server vet ./...`、`go -C server test ./...`（含新增 7 组核心单元测试：配置继承脱敏、路由键、Publisher 失败兜底、Relay/Purge、ProductDBManager 复用与 LRU、产品与单产品维护拦截、防建空库保护）以及全部 14 项后端文档/格式/架构/边界/全仓注释/契约/安全/性能校验；前端 Admin（56 项测试）与 Web（39 项测试）独立 `npm run check` 均通过。外部 MySQL 8.0 / RabbitMQ 真实集成测试（`RUN_INTEGRATION=1`）因当前环境未提供运行中的外部依赖实例而跳过，须在具备外部依赖的测试环境补测。
- 流程日志与性能影响：新增 `product.provision.*`、`outbox.written/relayed/relay_failed/dead/purge.*` 结构化 JSON 日志及对应指标；Outbox 仅在主库建单表扫描，开销不随产品数量增长；多产品连接池经 `ProductDBManager` 复用并受 `max_open_conns`、`conn_max_idle_time` 与 `max_cached_pools` 上限约束。
- 风险和回滚：业务事务提交后、发消息前进程崩溃的消息丢失风险已在 ADR 0003 明确接受（建库消息可通过后台“重新建库”恢复）；回滚只需回退应用代码，主库新表、Outbox 未发送记录与已创建产品库均保留不删，不影响既有后台功能。

## [2026-09-21] 全栈架构 — 事务、消息管线与前端模块职责整理

- 需求/业务域编号：ARCH-REF-001、ADMIN-001、FE-ARCH-001。
- 变更范围：事务作用域 Provider 集合、Repository 转换/错误映射、消息客户端与 Worker 消费/处理/确认策略拆分；Admin 路由清单、启动模块和页面 composable；双私有 API Client 内部分责及 Web 视图加载；新增集中测试和边界门禁。
- API/数据/权限/消息影响：OpenAPI、Ent schema、权限码、消息 JSON 和 ACK/重试/DLQ 语义均不变；无迁移、新增运行时依赖或跨应用共享包；Admin 新增 @types/node 开发依赖和锁定记录，用于应用自身的隔离脚本测试类型检查。
- 验证：分项验证已通过 Go 单元/契约测试（含事务绑定、Repository 映射、Worker 20 个时序场景）、vet、格式、架构/业务注释/契约/密钥/文档/日志/性能门禁；Admin 8 文件 56 项测试、Web 7 文件 39 项测试及两套独立 check/生产构建通过。最终 `go run github.com/go-task/task/v3/cmd/task@v3.44.1 validate` 已完整执行通过（退出码 0）。`go test -tags=integration ./tests/integration/... -v` 编译通过，3 项测试因未设置 RUN_INTEGRATION=1 安全跳过，未实测外部 MySQL/RabbitMQ。未执行浏览器视觉矩阵。当前目录无 .git，不能执行提交级差异校验或创建分阶段提交；Task CLI 未全局安装，使用固定版本 go run 运行相同 Taskfile。
- 流程日志与性能影响：保留现有日志字段、错误码及指标语义，未增加 SQL、HTTP 或消息请求；生产构建入口 Admin JS 515.08 kB（gzip 178.38 kB）、Web JS 98.42 kB（gzip 38.64 kB）；PC/Mobile 视图仍为独立异步 chunk。Admin 既有 >500 kB 提醒继续存在；未声称外部 P50/P95 改善。
- 风险和回滚：主要风险为事务作用域逃逸、确认顺序改变、路由权限漂移与拆分后导入错误，均由行为测试和门禁覆盖。恢复此变更前的应用源码与对应构建即可回滚，不需要数据库或消息迁移。外部 MySQL/RabbitMQ 与浏览器视觉矩阵未验证时须明确记录。

## [2026-08-24] 前端架构 — Admin 与 Web 双应用完全隔离

- 需求/业务域编号：FE-ARCH-001、ADMIN-001
- 变更范围：先行固化前端双应用架构和验收基线；Admin 定义为使用 Element Plus 的 PC-only 后台，覆盖登录、会话、权限菜单和既有 ADMIN-001 页面；Web 定义为单应用 PC/Mobile 成对视图架构，本期只交付首页壳层和异常状态。两个应用分别维护依赖、锁文件、配置、源码、测试、素材、样式、构建产物和私有同名 `@project/api-client`，禁止共享运行时资源；前端测试从根级集中目录迁入各应用。
- API/数据/权限/消息影响：OpenAPI 路径、方法、Schema、错误码、Bearer 鉴权、权限码、MySQL、RabbitMQ 和服务端行为均不变；Admin/Web 将分别从唯一 OpenAPI 生成私有客户端。前端权限矩阵新增菜单、路由、页面动作和辅助目录请求的统一约束，但不新增服务端权限码；管理员组和权限目录按既有契约解包 `data.items`。
- 验证：两个应用分别执行 `npm ci` 成功；Admin `npm run check` 通过格式、Lint、类型、OpenAPI 重新生成漂移、禁止手写请求、隔离、6 个测试文件/41 个测试和生产构建，Web 对等门禁通过 7 个测试文件/36 个测试。`node server/tests/validation/check-docs.mjs`、`check-changelog.mjs`、`check-performance.mjs` 通过。本机没有全局 Task CLI，已用 `go run github.com/go-task/task/v3/cmd/task@v3.44.1 validate` 完整执行发布门禁并通过。当前目录无 `.git` 元数据，无法执行工作树差异、生成文件 `git diff` 或提交级校验；浏览器控制运行时没有可用浏览器，未执行 1366x768、1440x900、375x812、820x1180 视觉矩阵，须在具备 Chromium 的 CI 或工作站补测。
- 流程日志与性能影响：两份私有客户端均设置 `X-Request-ID`，失败状态保留服务端 `requestId`，不改变后端审计、数据库或消息日志。Admin 初次入口 JS 为 514.66 kB（gzip 178.16 kB），最终修复后为 514.87 kB（gzip 178.29 kB），仍有 Vite 大于 500 kB 告警；Web 初次入口 JS 为 98.32 kB（gzip 38.58 kB），最终为 98.37 kB（gzip 38.61 kB），且 PC/Mobile 页面保持独立异步 chunk。完全隔离导致两份客户端的重复空间为已接受成本；浏览器首屏、交互、P50/P95 和真实接口等待尚未测量。
- 风险和回滚：主要风险是同名私有包错误解析、遗留根 `node_modules` 掩盖依赖、权限规则不一致、触屏 PC 误判 Mobile、PC/Mobile 视图漂移及 Task/CI 未同步。前端根 package、锁文件和运行时源码已删除，但本机仍有 `.gitignore` 下的 `frontend/node_modules` 遗留目录；两次清理尝试均被环境策略在进程创建前阻断，该目录不属于交付文件，CI 从两个应用各自执行 `npm ci`，后续应在允许安全递归删除的环境中清理。回滚时恢复原前端根 workspace、共享客户端、集中测试配置和两个应用旧入口；无后端、数据库、权限或消息回滚。回滚后不得保留只完成一半的新目录或让两种依赖模式并存。

## [2026-08-21] 平台基础设施 — 服务端分层解耦与可靠性整改

- 需求/业务域编号：PLATFORM-004、ADMIN-001
- 变更范围：新增无 Gin/Ent 依赖的 admin 领域模型和领域错误；API v1 改用窄 Usecase 接口及显式 DTO，Biz/Repository/Data 恢复单向依赖；管理员组、root 初始化和日志清理改为真实事务；统一管理写操作审计；Worker 增加精确事件注册表、成功后幂等标记、确认式发布/重试、指标和持久化 DLQ；删除未使用缓存、邮件、helper 与旧 JWT Gin Middleware，并增加密钥扫描。
- API/数据/权限/消息影响：URL、HTTP 方法、状态码、响应 envelope、权限码和 MySQL 表结构不变；OpenAPI 补齐 operationId、参数、请求体、分页和 400/401/403/404/409/500 Schema，已重新生成 `@project/api-client`；未修改 Ent Schema、未产生迁移；未知/非法事件由静默消费改为 DLQ，处理成功后才写 `consumer + message_id`，publisher/retry 均等待 deferred confirm。
- 验证：已通过 `go run github.com/go-task/task/v3/cmd/task@v3.44.1 validate` 完整执行统一门禁，包括 `gofmt`/`go vet ./...`/`go test ./...`、Wire、OpenAPI 客户端、前端格式/Lint/类型/测试、Go 导入图、Operate 事务、Gin/OpenAPI、密钥、Ent/MySQL/Provider/文档/日志/性能校验；`go test -tags=integration ./tests/integration/...` 亦通过编译，但未设置 `RUN_INTEGRATION=1`，外部链路安全跳过。当前工作站没有全局 Task CLI；外部 MySQL/RabbitMQ 未提供，真实链路仍须在受控环境执行 `task integration:test`。
- 流程日志与性能影响：审计失败记录请求、操作者、权限、动作、目标、结果和错误码且不改写业务响应；消息失败日志记录 message/event/correlation/retry 上下文并更新注入指标。组列表成员数由加载全部管理员实体改为单次聚合查询，组关联校验改为批量查询；本机未连接外部数据库/消息代理，P50/P95 与吞吐需按性能文档补测。
- 风险和回滚：直接发布仍不具备数据库与消息原子性，确认失败只告警和计数；处理器必须按 `message_id` 保证自身副作用幂等。回滚可恢复上一应用与生成客户端，无数据库回滚；疑似 webhook 凭据已从工作区移除，仍必须由运维在仓库外撤销或轮换并视需要清理历史。

## [2026-07-31] 平台基础设施 — 服务分层、公共 HTTP 能力与业务注释门禁

- 需求/业务域编号：PLATFORM-003
- 变更范围：新增 `services/common` 的 Health 与 HTTP 中间件 Provider；admin 重构为模块化 Repository、Usecase、`api/v1` Server 和路由；api 重构为公共健康检查路由与服务级 engine；管理员受控命令改为 Wire 装配；管理端认证与权限校验拆分为独立 Gin 中间件；业务层函数补齐中文职责与关键约束注释，并加入 AST 门禁。
- API/数据/权限/消息影响：OpenAPI、路径、方法、响应、JWT/RBAC 权限、Ent 模型及 RabbitMQ 语义均不变；前端 API Client 无变更。
- 验证：已重新生成 api、admin、bootstrap、purge-logs Wire 文件，执行 Go 格式化、`go vet ./...`、`go test ./...`、README/CHANGELOG/Ent/MySQL/Provider/Wire/业务注释/流程日志/性能校验；当前工作站未安装 Task，故无法直接执行 `task validate`，前端等价检查单独执行。
- 流程日志与性能影响：请求追踪、访问日志、CORS 与 HTTP 审计挂钩统一到 common；业务审计记录仍由 AuditLog Usecase 写入。未改变 SQL 或外部调用，需在受控环境比对健康、认证和列表时延。
- 风险和回滚：主要风险是路由/中间件装配偏差；回滚时恢复上一应用版本及对应 Wire 生成文件，无需数据迁移或前端回滚。

## [2026-07-31] 平台基础设施 — Provider 分层与集中黑盒测试

- 需求/业务域编号：PLATFORM-002
- 变更范围：配置回归参考项目的 `conf` Provider；MySQL 数据访问拆分为表级 Provider 与多表 Operate Provider；RabbitMQ 统一为单一 Provider；后端和前端测试、夹具及校验集中至顶层 tests 目录。
- API/数据/权限/消息影响：OpenAPI、Ent Schema 和权限语义不变；数据访问不再在 internal Repository 构造查询；RabbitMQ 仍使用事务提交后直连发布、publisher confirm、重试与死信。
- 验证：已重新生成 API/Admin Wire，执行 Go 编译和集中单元测试；前端集中 Vitest 测试、类型检查和 Lint 由 `task validate` 统一执行。外部 MySQL、Redis、RabbitMQ 集成测试仅在 `RUN_INTEGRATION=1` 时执行。
- 流程日志与性能影响：消息发布失败继续要求记录结构化事件上下文和指标；性能基线与流程日志校验脚本迁入 `server/tests/validation`。
- 风险和回滚：实际配置改为显式 `-config`/`CONFIG_FILE`，部署需提供未提交配置；回滚时恢复旧代码和配置样例，不能恢复已删除的真实凭据。

## [2026-07-30] 后台管理 — 管理员、RBAC 与审计日志

- 需求/业务域编号：ADMIN-001
- 变更范围：新增后台本地登录、管理员与管理员组管理、版本化 API 权限目录、操作日志和登录日志页面/API；新增 root 初始化和日志清理受控命令。
- API/数据/权限/消息影响：OpenAPI 新增 `/admin/v1/auth`、管理员、管理员组、权限和日志接口；MySQL Ent 新增管理员、组、权限、会话及日志模型；使用多组 RBAC 与 Bearer JWT；不新增消息事件。
- 验证：已生成 Ent 与 admin Wire、生成 OpenAPI TypeScript 客户端；通过后台认证/业务包测试、Go vet、前端 lint/格式/类型/单元测试/生产构建，以及 OpenAPI、文档、流程日志、性能和架构检查。本机未安装 Task，且全量 Go 测试在 Windows 链接阶段超时，未完成完整 `task validate`。
- 流程日志与性能影响：写操作记录脱敏审计数据，登录成功/失败/登出记录登录日志；新增管理列表与日志查询后应在外部 MySQL 环境记录分页 P95。
- 风险和回滚：需先显式运行 MySQL 迁移并受控初始化 root；回滚应用前保留审计表，管理员与会话数据不自动回退，root 密码可通过受控 bootstrap 流程重新初始化。

## [2026-07-30] 平台基础设施 — MySQL 与直连 RabbitMQ

- 需求/业务域编号：PLATFORM-001
- 变更范围：关系数据库统一切换为 MySQL 8.0；移除 Outbox、PostgreSQL 和项目内全部 Docker 构建/编排文件；Worker 改为直接消费 RabbitMQ。
- API/数据/权限/消息影响：健康检查契约与匿名访问不变；删除 `OutboxEvent`，保留 `ProcessedMessage` 的 `consumer + message_id` 幂等约束；业务事务提交后可直接通过 publisher confirm 发布 RabbitMQ 事件。
- 验证：已执行 Ent/Wire 生成、Go 格式与静态校验、后端/前端测试、OpenAPI、README、流程日志、性能和架构校验；当前工作站未安装 Task，故以 `Taskfile.yml` 对应原生命令完成等价验证。外部集成依赖仅在 `RUN_INTEGRATION=1` 时通过 `task integration:test` 验证。
- 流程日志与性能影响：发布确认失败必须记录结构化错误、事件 ID、类型和关联 ID，并增加失败指标；性能记录继续覆盖 Worker 重试、DLQ 和消费延迟。
- 风险和回滚：数据库事务与直接发布不具原子性，发布失败可能丢失异步事件且不会回滚已提交业务；如需可靠投递，必须新建 ADR 后恢复 Outbox 或采用其他可靠投递方案。回滚时恢复上一应用版本和对应数据库迁移，不自动重放缺失事件。
