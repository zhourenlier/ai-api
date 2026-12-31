# 核心业务更新日志

本文件是项目唯一的核心业务更新日志。新增条目必须按日期倒序放在最前方，并使用规定标题和完整字段。

## [2026-12-31] 经营数据大盘 — 落地双库日汇总表、Redis HLL 日活、Worker 定时滚动聚合与 ECharts 双视角工作台

- 需求/业务域编号：DASHBOARD-001（详见 `docs/features/dashboard.md`）。
- 变更范围：
  1. 双库版本化迁移：产品子库新增 `server/migrations/product/20261231000001_add_dashboard_stats.sql`（`stat_daily_overview`、`stat_daily_plan`，同步升级 `model.ProductSchemaVersion = "20261231000001"` 与 `atlas.sum`）；主库新增 `server/migrations/master/20261231000002_add_stat_platform_daily.sql`（`stat_platform_daily` 与 `atlas.sum`）。
  2. Redis HyperLogLog 日活与 Worker 滚动聚合：新增 `server/pkg/redisx/{dau_store.go,keys/dashboard.go}`（Redis 5.x 原生 `PFADD`/`PFCOUNT` 异常静默降级）并在 `pkg/httpmw/user_auth.go` 与 `services/api/cmd/server/wire.go` 接入零阻塞日活打点；新增 `server/data/{default,product}/dashboard.go` 与 `server/services/worker/internal/worker/stat_rollup.go`（每 10 分钟刷新当日、每日 01:00 固化前日、幂等 Upsert、数据库活跃人数兜底，支持 `-run-once=rollup:stats`）。
  3. 管理端大盘 API、权限与 OpenAPI：`services/admin/model/permissions.go` 新增 `system.dashboard.read` 与 `product.dashboard.read`；新增 `services/admin/{model,internal/repository,internal/biz,api/v1}/dashboard.go`，注册 `GET /admin/v1/dashboard/platform`（严格按 `Principal.AllowedProductIDSlice()` 聚合）与 `GET /admin/v1/dashboard/product`（受 `CheckProductScope` 保护，含转化漏斗、套餐 Top 10 与渠道转化 Top 10）；同步 `openapi.yaml` 并重生成 `admin`/`api`/`worker` Wire 与双端 `generated.ts`。
  4. 管理端 ECharts 工作台与测试：安装 `echarts`（按需引入折线/柱状/漏斗图与 `onUnmounted` 严格释放）；新增 Admin SDK `packages/api-client/src/modules/dashboard.ts`；升级 `src/modules/dashboard/{DashboardPage.vue,useDashboardPage.ts,DashboardChart.vue}` 支持平台/单产品双视角、日期快捷切换与产品上下文自动刷新；新增 `server/tests/unit/dashboard_test.go`、`frontend/apps/admin/tests/dashboard-page.spec.ts` 并同步 `docs/features/dashboard.md`、`docs/features/README.md` 与 `docs/01_requirements.md`。
- API/数据/权限/消息影响：主库新增 `stat_platform_daily`，产品子库新增 `stat_daily_overview`/`stat_daily_plan`（`ProductSchemaVersion` 升至 `20261231000001`）；新增 2 条读权限码与 2 个只读 OpenAPI 接口；无 MQ 拓扑变更。
- 验证：已运行全量 `node scripts/validate.mjs` 全部 35 项门禁 + `go test -race -count=1 ./...` + Admin（含 ECharts）/Web 双端单测与构建 100% 通过（耗时 115.1s）；已完成本地真机 E2E 审计（`cmd/migrate --scope=products` 升级 `project_test` 至 `20261231000001`、主库落盘 `stat_platform_daily`、`cmd/seed` 同步 65 条权限码、`worker -run-once=rollup:stats` 聚合今日+昨日成功；并在 E2E 中捕获并修复 `ListTopSources` SQL 将 `sources.name` 误写为 `s.code` 的真实列名缺陷；修复后复测 `GET /dashboard/platform`（`7ms`）与 `GET /dashboard/product`（`37ms`）全部通过、超 90 天与反转日期返 `400 INVALID_DATE_RANGE`、20 并发压测 20/20 通过 `goroutines=4->6`、`stat_platform_daily` 命中唯一复合索引耗时 `0.079ms`、`0 idle in transaction`，运行日志 `0 ERROR`）。
- 流程日志与性能影响：大盘查询全部直读按 `stat_date` 索引的预聚合日汇总表，避免实时全表扫描业务大表；DAU 打点采用 Redis HyperLogLog 固定 12KB/天极低内存占用。
- 风险和回滚：全部为增量汇总表与只读接口，无权限账号工作台自动保持原欢迎卡片；回滚仅需回退代码版本，严禁物理删表。

## [2026-12-31] 管理员数据范围 — 落地按管理员组配置产品访问范围、多组并集鉴权与 `403 PRODUCT_FORBIDDEN` 越权拦截

- 需求/业务域编号：ADMIN-DATA-SCOPE-001（详见 `docs/features/admin-data-scope.md`）。
- 变更范围：
  1. 主库版本化迁移与 Ent 模型：新增 `server/migrations/master/20261231000001_add_admin_group_product_scope.sql`（同步 `atlas.sum`），在 `admin_roles` 新增 `all_products BOOLEAN NOT NULL DEFAULT TRUE` 并创建 `admin_group_products(group_id, product_id)` 多对多关联表及索引；同步更新 Ent `AdminGroup`/`Product` Schema 与生成代码。
  2. 数据层、认证主体与单点越权拦截：`data/default/{admin_group,admin,product,maintenance_notice}.go` 扩展产品范围预加载、写入与按授权产品 ID 过滤查询；`services/admin/model/principal.go` 新增 `AllProducts`/`AllowedProductIDs` 与 `CanAccessProduct`；`biz/auth.go` 按多组并集计算主体范围；`server/auth.go` 新增 `CheckProductScope` 中间件并挂载于 `ProductScopedAuth` 路由组（紧随 `ResolveProduct` 之后），拦截越权产品请求返回 `403 PRODUCT_FORBIDDEN`。
  3. 平台接口收敛与 OpenAPI：`ProductUsecase` 与 `MaintenanceNoticeUsecase` 全面按主体范围过滤列表并拦截越权详情/修改/建库/删除；`AdminGroupServer` 与 `response.go` 同步支持 `allProducts`/`productIds`/`allowedProductIds`；更新 `openapi.yaml` 并重生成 `admin` Wire 与双端 `generated.ts`。
  4. 管理后台 UI 与集中测试：`GroupsPage.vue` 与 `useGroupsPage.ts` 新增「产品数据范围」列与“全部产品 / 指定产品集合”配置表单；`product-store.ts` 自动按授权列表淘汰本地缓存的越权产品；新增 `server/tests/unit/admin_data_scope_test.go` 并同步 `docs/features/admin-data-scope.md`、`docs/features/README.md` 与 `docs/01_requirements.md`。
- API/数据/权限/消息影响：主库 `admin_roles` 新增向后兼容列 `all_products` 及关联表 `admin_group_products`；OpenAPI 扩展 `Principal`/`AdminGroup`/`AdminGroupRequest` 可选字段；无新增权限码、无 MQ 拓扑变更。
- 验证：已运行全量 `node scripts/validate.mjs` 全部 35 项门禁 + `go test -race -count=1 ./...` + Admin/Web 双端单测与构建 100% 通过；已完成本地真机 E2E 审计（本地主库 `project_master` 落盘 `20261231000001_add_admin_group_product_scope.sql`，实测零产品组访问 `/products/:id`、`/product-users` 与 `/batch/query` 子请求均精准拦截返回 `403 PRODUCT_FORBIDDEN`、`/products/options` 返回空数组；授权单产品后无需重登立即生效 `200 OK`；切回 `allProducts: true` 恢复全产品可见；20 并发 `ProductScopedAuth` 压测 20/20 通过 `goroutines=4->6`、`heapKB=476->457`；`admin_group_products` 查询命中主键索引 `admin_group_products_pkey` 耗时 `0.063ms`、`0 idle in transaction`，运行日志 `0 ERROR / 0 WARN`）。
- 流程日志与性能影响：认证阶段一次性预加载所属组产品 ID 并在内存中 O(1) 判定 `CanAccessProduct`，越权请求在打开产品子库连接前即刻短路返回 `403 PRODUCT_FORBIDDEN`。
- 风险和回滚：所有存量管理员组默认 `all_products = TRUE` 保持 100% 向后兼容；回滚仅需回退代码版本，严禁物理删表或删列。

## [2026-12-31] 可观测性与运维告警 — 落地 Prometheus 指标端点、W3C `traceparent` 全链路追踪与企业微信巡检告警

- 需求/业务域编号：OBSERVABILITY-001（详见 `docs/features/observability.md`）。
- 变更范围：
  1. 配置与 Prometheus 指标升级：新增 `server/conf/observability_config.go` 并挂载至 `Configs.Observability`（同步 `config.example.yaml`）；引入 `github.com/prometheus/client_golang@v1.22.0`（保持 `go 1.24`），重构 `server/pkg/observability/metrics.go` 为独立 Registry 指标引擎（100% 兼容原有 `Increment`/`Add`/`Snapshot`，新增 HTTP 黄金指标 `http_requests_total`/`http_request_duration_seconds`/`http_requests_in_flight`、主库 `sql.DBStats` 采集与 Outbox/告警指标）；新增 `metrics_server.go` 提供四服务独立内网 `/metrics` 监听（默认 `127.0.0.1:9000~9003`）与 IP/CIDR 白名单保护。
  2. W3C `traceparent` 全链路追踪：新增 `server/pkg/observability/trace.go`（纯标准库解析/生成与包私有 Context 键），在 `pkg/httpmw/middleware.go` 接入 `traceparent` 解析/回写、HTTP 指标埋点与 `slog trace_id` 字段关联（CORS 放行 `traceparent`）；在 `pkg/messaging/{client,publisher}.go` 与 `services/worker/consumer/consumer.go` 实现 AMQP 消息头与 Outbox 兜底全链路透传 `traceparent`。
  3. 企业微信群机器人告警与 Worker 周期巡检：新增 `server/pkg/alert/{alert,wecom_sender,log_sender,dispatcher}.go`（纯标准库企业微信 Markdown 卡片、生产官方 HTTPS 域名强校验、禁 30x、URL `key` 自动脱敏、未配置自动降级日志桩）；新增 `server/pkg/redisx/{alert_dedup.go,keys/alert.go}`（Redis 5.x 兼容 `SET NX EX` 静默去重 + 本地有界 Map 降级）；新增 `services/worker/internal/worker/alert_inspector.go` 周期巡检 Outbox 死信/积压、短信连续失败与 DLQ 增长并支持 `-run-once=inspect:alerts`；更新全部 4 服务 `wire.go`（自动注册主库 `DBStats`）并重生成 `wire_gen.go`。
  4. 告警规则模板、测试与文档：新增 `server/deploy/monitoring/alerts.yml`（8 条生产级 Prometheus 规则）与集中单测 `server/tests/unit/observability_test.go`，同步 `docs/features/observability.md`、`docs/features/README.md`、`docs/01_requirements.md` 与 `docs/00_project_map.md`。
- API/数据/权限/消息影响：无数据库迁移、无 OpenAPI 业务接口变更、无新增权限码；HTTP 响应头新增 `traceparent`，AMQP 消息头新增 `traceparent`（完全向后兼容）；四服务新增独立内网 `/metrics` 端口。
- 验证：已运行全量 `node scripts/validate.mjs` 全部 35 项门禁 + `go test -race -count=1 ./...` + Admin/Web 双端单测与构建 100% 通过（耗时 210.0s）；已完成本地真机 E2E 审计（实测 `api`/`admin`/`worker` 三进程独立内网 `/metrics` 返回完整 Prometheus 文本含 `http_requests_total`/`http_request_duration_seconds`/`go_sql_open_connections{db_name="master"}`/`outbox_pending_count`/`outbox_dead_count`；携带自定义 W3C `traceparent` 经 `POST /api/v1/events/report` → RabbitMQ → Worker 消费并在 `api` 与 `worker` 结构化日志中同时检出同一 `trace_id`；实测企业微信群机器人真实 Markdown 推送返回 `errcode=0` 且同告警键在静默窗口内被真实 Redis 准确抑制 `sent=1/suppressed=1`；`worker -run-once=inspect:alerts` 巡检通过；20 并发 `/metrics` 抓取 20/20 通过 `goroutines=10->12`、`heapKB=742->705`；`outbox_events` 聚合查询 `EXPLAIN` 耗时 `0.128ms`、`0 idle in transaction`，三进程日志均为 `0 ERROR / 0 WARN`）。
- 流程日志与性能影响：HTTP 请求与 Worker 消费结构化日志新增 `trace_id` 字段便于跨进程排查；Prometheus 采集使用独立无锁原子计数与直方图，热路径开销微秒级。
- 风险和回滚：支持通过配置项一键关闭 `observability.metrics.enabled`、`observability.tracing.enabled` 或将 `observability.alert.provider` 切回 `log`，无数据结构变更。

## [2026-12-30] 管理员安全 — 落地登录失败锁定、全局 IP 白名单、密码策略与谷歌验证器 TOTP 2FA

- 需求/业务域编号：ADMIN-SECURITY-001（详见 `docs/features/admin-security.md`）。
- 变更范围：
  1. 主库版本化迁移与 Ent 模型：新增 `server/migrations/master/20261230000001_add_admin_security.sql`（同步 `atlas.sum`），在主库 `admins` 表新增 `totp_secret_enc`、`totp_enabled`、`password_changed_at` 3 列，并同步更新 Ent Schema（`data/default/ent/schema/admin.go`）与主库仓储（`data/default/admin.go`）。
  2. TOTP 引擎、Redis 安全存储与配置：新增零外部依赖 `server/pkg/totp/`（RFC 6238 TOTP 生成/±1 步长核验与 `AES-256-GCM` 密钥加解密）；新增 `server/pkg/redisx/{admin_security_store.go,keys/admin_security.go}`（兼容 Redis 5.x，涵盖失败计数、锁定、两步登录挑战、临时绑定密钥与 90s 动态码防重放，无 Redis 时优雅降级）；新增 `server/conf/admin_security_config.go`（IP/CIDR 白名单、登录锁定、密码策略、TOTP 默认配置）及 `config.example.yaml` 对应段，`ratelimit_config.go` 新增 `POST /admin/v1/auth/login/totp` 限流规则。
  3. 管理端业务与接口路由：`services/admin` 新增密码复杂度与龄期校验（`biz/password_policy.go`）、两步 TOTP 登录/自助安全中心/超管解锁与重置 2FA（`biz/security.go`、`biz/auth.go`、`biz/admin.go`）、认证层全局 IP 白名单拦截（`server/auth.go`）；`api/router.go` 更新 `auditAuth` 支持无独立权限码的自助写路由审计，并注册 `/auth/login/totp`、`/auth/security`、`/auth/password`、`/auth/security/totp/{setup,enable,disable}`、`/admins/:id/{reset-totp,unlock}`；重生成全部 4 服务 Wire 代码。
  4. OpenAPI、私有 SDK 与管理后台页面：`openapi.yaml` 同步全部 8 个新增/扩展管理端接口并重生成双端 `generated.ts`；Admin 私有 `@project/api-client` 封装对应强类型方法；Admin 前端升级 `LoginPage.vue` 支持两步 2FA 登录，新增「系统 → 账号安全」（`/security`，使用 `qrcode` 离线渲染二维码、一键复制 Base32 密钥、启用/关闭 2FA、自助改密与安全概览），`AdminLayout.vue` 新增密码过期非阻塞提醒横幅与下拉入口，`AdminsPage.vue` 新增 2FA/锁定状态标签及“重置 2FA”/“解锁”操作（复用 `runWithConfirm` 且受 `isRoot` 保护）。
  5. 集中测试与文档：新增后端单测 `server/tests/unit/admin_security_test.go` 与前端单测 `frontend/apps/admin/tests/security-center.spec.ts`，同步更新导航/页面/会话单测与 `docs/features/admin-security.md`、`docs/features/README.md`、`docs/01_requirements.md`、`docs/00_project_map.md`。
- API/数据/权限/消息影响：主库 `admins` 新增 3 个向后兼容列；OpenAPI 新增 8 个管理端安全接口并扩展 `LoginResponse`/`Principal`/`Admin` 字段；复用现有 `system.admin.update` 权限码，无新增权限码、无 MQ 拓扑变更。
- 验证：已运行全量 `node scripts/validate.mjs` 全部 35 项门禁 + `go test -race -count=1 ./...` + Admin/Web 双端单测与构建 100% 通过（耗时 145.1s）；已完成本地真机 E2E 审计（本地主库 `project_master` 落盘 `20261230000001_add_admin_security.sql` 3 列，实测弱密码拒绝 `400 INVALID_PASSWORD`、5 次登录失败锁定 `403 ACCOUNT_LOCKED`、超管解锁、TOTP 扫码绑定与两步登录、同码重放拦截 `401 TOTP_CODE_REUSED`、自助改密、超管重置 2FA、全局 IP 白名单拦截 `403 ADMIN_IP_FORBIDDEN`、20 并发 `/auth/security` 全过 `goroutines=4->6`、`admins` 表 `EXPLAIN (ANALYZE, BUFFERS)` 耗时 `0.012~0.053ms`、`0 idle in transaction`，运行日志 105 条 `0 ERROR / 0 WARN`）。
- 流程日志与性能影响：新增 `admin_security` 认证 IP 拦截、登录锁定、2FA 启用/关闭/重置与改密全链路操作审计日志；登录热路径仅增加轻量 Redis 读写与单次 HMAC-SHA1 计算，无额外数据库表关联开销。
- 风险和回滚：默认 `admin_security.ip_whitelist` 为空且 `totp_enabled` 默认为 `false`，对存量管理员 100% 向后兼容；支持通过清空 `ip_whitelist` 或设 `password_policy.max_age_days: 0` 动态降级，严禁物理删列。

## [2026-12-30] 限流与防刷 — 落地 Redis 原子限流、16 分片有界 LRU 降级、HTTP `429` 与双端 SDK 识别

- 需求/业务域编号：RATE-LIMIT-001（详见 `docs/features/rate-limiting.md` 与 `server/docs/adr/0006-rate-limiting.md`）。
- 变更范围：
  1. 配置与可观测指标：新增 `server/conf/ratelimit_config.go`（默认 `enabled: true`、`dry_run: false`、`local_shard_limit: 1024`、`syskey_default: 600/1m/120` 及首批 23 条关键路由默认规则表）；扩展 `server/conf/config.go`（`Http.TrustedProxies` 与 `Configs.RateLimit`）与 `server/deploy/configs/config.example.yaml`；`server/pkg/observability/metrics.go` 新增 4 项限流指标计数器。
  2. Redis 原子令牌桶与本地降级：新增 `server/pkg/redisx/keys/ratelimit.go`（统一 `rl:{scope}:{dimension}:{id}`，对 `phone`/`email`/`device` 自动 SHA-256 摘要防明文 PII）、`server/pkg/redisx/ratelimit.go`（纯 Redis 5.x 兼容 `HMGET`/`HMSET`/`PEXPIRE` 单 RTT Lua 脚本、`EVALSHA` + `NOSCRIPT` 回退、30s 节流降级日志）与 `server/pkg/redisx/ratelimit_local.go`（零新依赖 16 分片有界 LRU 令牌桶），并在 `redisx.ProviderSet` 注册 `NewRateLimiter`。
  3. HTTP 限流中间件与安全边界修复：新增 `server/pkg/httpmw/ratelimit.go`（`global`/`product`/`ip`/`device`/`user`/`admin` 多维度、`sysKey` 独立高额度桶、`dry_run` 观察模式、`SetTrustedProxies` 防 `X-Forwarded-For` 伪造）；`server/pkg/httpmw/middleware.go` 在 `Access-Control-Expose-Headers` 补齐 `Retry-After`；扩展 `services/{api,admin}/model/error.go` 与 `response.go`/`httpkit.go` 支持 `RetryAfterSeconds` 自动输出 `Retry-After` 响应头。
  4. 双服务挂载与业务层身份维度：`api` 在 `ResolveDevice` 后、`CryptoTransport` 前挂载 `RateLimit`（解密前短路防 DoS），新增 `services/api/internal/biz/ratelimit_guard.go` 并在短信/邮件发送及手机/邮箱登录用例补齐摘要化 `phone`/`email` 维度限流（`sysKey` 跳过公网身份桶）；`admin` 在登录与 `/batch/query` 挂载限流；`/batch/query` 子请求继续经过目标路由限流防绕过；重生成双服务 Wire 代码。
  5. OpenAPI 与双端私有 SDK：`openapi.yaml` 首批 23 条关键 `POST` 接口同步引用 `TooManyRequests`（`429` + `Retry-After`）并重生成双端 `generated.ts`；Admin 与 Web 私有 `@project/api-client` 均解析 `Retry-After`（正整数秒与 HTTP-date）并在 `ApiError` 透出 `retryAfterSeconds` 与 `isRateLimited`（Web 扩展可选 `HttpResponse.getHeader`、`WebErrorCode.{RATE_LIMITED,QUOTA_EXCEEDED}` 与 `kind: 'rate-limited'`）。
  6. 集中测试与文档：新增 `server/tests/unit/rate_limit_test.go` 及补充 Admin/Web SDK `429` 单测，同步功能规格、索引、需求基线、`00_project_map.md` 与 `pkg/{redisx,httpmw}/README.md`。
- API/数据/权限/消息影响：23 条 OpenAPI 接口新增 `429` 响应声明与双端 SDK 类型；无数据库迁移、无新增权限码、无 MQ 拓扑变更。
- 验证：运行全量 `node scripts/validate.mjs` 前 32 项门禁/双端单测与构建一次通过；单测发现并修复了 1 处真实安全漏洞（`pkg/httpmw/batch/executor.go` 内存子请求未透传外层 `ClientIP` 导致跳过子路由 IP 限流）与 1 处注释误匹配，修复后重跑 `node scripts/validate.mjs --only=server,test` 全部 12/12 项通过（`tests/contract` 2.548s、`tests/unit` 6.718s，`go test -race` 0 失败）。已完成本地真机 E2E 审计（真实 Redis + Admin `:8001` + API `:8000`）：实测 Admin 登录/API 滑块触发 `429 RATE_LIMITED` + 正整数 `Retry-After`、CORS 暴露 `Retry-After`、`CryptoTransport` 加密前短路（`429` 而非 `DECRYPT_FAILED`）、`sysKey` 独立桶放行（`200 OK`）、跨设备同手机号触发业务层限流且 Redis Key 零明文 PII、50 并发上报压测精准 `pass=40 / 429=10 / 0个5xx`、以及派生配置 `dry_run: true` 观察模式不拦截；运行日志 `admin`（143 行）/`api`（219 行）均为 `0 ERROR / 0 WARN / 0 慢请求(>100ms)`。
- 流程日志与性能影响：新增 `rate limit blocked request` 与节流 `WARN` 降级日志，关键路由单次 Redis 判定仅 1 RTT，超限流量在 `CryptoTransport` RSA/AES 解密前直接拦截降低 CPU 损耗。
- 风险和回滚：支持通过配置 `ratelimit.enabled: false` 一键关闭或 `ratelimit.dry_run: true` 切换观察模式，无数据库结构变更。

## [2026-12-30] 短信网关与发送流水 — 阿里云/腾讯云原生驱动、产品级覆盖、阶梯退避与 `sms_send_logs` 分区治理

- 需求/业务域编号：SMS-GATEWAY-001（规格文档见 `docs/features/sms-gateway.md`）。
- 变更范围：
  1. 零新增 SDK 双云短信驱动（`server/pkg/sms/`）：基于 Go 标准库原生实现阿里云 V3 `ACS3-HMAC-SHA256`（`aliyun_sender.go`，支持自动继承一级 `aliyun` AK/SK、清洗 `+86`）与腾讯云 V3 `TC3-HMAC-SHA256`（`tencent_sender.go`，补齐 `+86` E.164 并双层校验 `Response.Error` 与 `SendStatusSet[0].Code == "Ok"`）；独立禁重定向 `http.Client` + 单次请求显式超时，生产环境强制官方 HTTPS 域名；新增错误码瞬时/永久分级（`errors.go`）与 `SanitizeErrorMessage` 隐私脱敏（抹除验证码明文、手机号、URL 凭证参数并截断 500 字符）。
  2. 全局与产品级覆盖配置（`server/conf/sms_config.go`、`server/model/{product_setting,sms,sms_log}.go`、`server/data/product/setting.go`）：新增产品子库 `settings.sms` 读写，实现“产品场景 → 产品默认 → 全局场景 → 全局默认”签名优先级与“产品场景 → 全局场景”模板优先级，Worker 经 `redisx.GetOrLoad` 缓存 5m，Admin 更新后立即 `DeleteDetached` + 延迟双删。
  3. RabbitMQ 无冲突阶梯指数退避与 Worker 消费/清理（`server/pkg/messaging/{topology,client,publisher}.go`、`server/services/worker/`）：保留原 `{prefix}.sms.worker.retry`（15s）声明参数不变，新增 `.retry.2`（30s）与 `.retry.3`（60s）阶梯队列（开启延迟交换机时走 `15s→30s→60s` 延迟重投）；`consumer` 通过包私有键透传 `DeliveryMeta`；`SmsSendHandler` 使用 `context.WithoutCancel(ctx)` + 3s 短超时写 `sms_send_logs`，云网关成功但写日志失败时强制 `ACK` 防重复发信；新增 `purge_sms_send_logs.go`（90 天过期分区卸载 + `DEFAULT` 分批兜底清理）与 3 项指标（`sms_dispatched_failures_total`、`sms_send_log_write_failures_total`、`sms_send_logs_purged_total`）。
  4. 数据库迁移、Admin API 与管理后台页面：新增产品子库迁移 `20261230000002_add_sms_send_logs.sql`（按月范围分区 `PARTITION BY RANGE (created_at)` + `sms_send_logs_default`，零验证码明文列，同步升级 `ProductSchemaVersion`、Ent Schema、`partitions.go` 托管白名单与 `atlas.sum`）；新增权限码 `product.sms.read` 与 Admin 接口 `GET /admin/v1/sms-logs`、`GET/PATCH /admin/v1/product-settings/sms`（写路由经 `auditAuth` 审计）并同步 OpenAPI 与双端生成类型；Admin 新增「产品 → 短信记录」页面（`/sms-logs`）及「签名与模板设置」弹窗。
- API/数据/权限/消息影响：产品子库新增按月分区表 `sms_send_logs`（`ProductSchemaVersion` 升级至 `20261230000002`）；主库权限目录新增 `product.sms.read`；OpenAPI 新增 3 个管理端接口（无破坏性变更）；RabbitMQ `sms` 域新增 `.retry.2`/`.retry.3` 队列，存量 `.retry` 参数不变。
- 验证：已补充后端集中单测 `server/tests/unit/sms_gateway_test.go` 与前端单测 `frontend/apps/admin/tests/sms-logs-page.spec.ts`，运行 `node scripts/validate.mjs` 全量 35 项门禁 + `go test -race -count=1 ./...` + 双端构建 100% 通过；已完成本地真机 E2E 审计（`cmd/migrate --scope=products` 升级 `project_test` 至 `20261230000002` + `cmd/seed` 同步 63 条权限码；实测阿里云 ACS3 产品覆盖投递成功、腾讯云 TC3 全局默认回退成功、首投 503 经 15s 阶梯队列重试恢复落盘 `(retry=0,status=2)` 与 `(retry=1,status=1)`、永久错误 `isv.SMS_SIGNATURE_ILLEGAL` 0 重试直入 DLQ 且错误强脱敏；`worker -run-once=housekeeping:{log_partitions,sms_send_logs}` 均正常执行；PostgreSQL `EXPLAIN (ANALYZE, BUFFERS)` 实测命中分区裁剪与全部复合索引、0 `Seq Scan`、0 `idle in transaction`；并在 E2E 中顺带发现并加固了两处隐私脱敏点：`kv` 形态 `code=xxxxxx` 抹除与 Worker 结构化错误日志脱敏回传）。
- 流程日志与性能影响：新增 `sms.send_log.write_failed`、`sms_send_logs.purge.product_finished` 日志及 3 项短信可观测指标；`sms_send_logs` 按月分区 + 复合索引与 BRIN 索引保障列表查询与 90 天整月分区 `DETACH + DROP` O(1) 回收，产品短信覆盖经 Redis 5m 读穿缓存避免热路径频繁查库。
- 风险和回滚：默认 `sms.provider` 仍为 `log` 保持 100% 向后兼容；切至 `aliyun`/`tencent` 前须配齐全局或产品签名模板，回滚时只需将 `sms.provider` 切回 `log` 或回退代码版本，禁止物理删表。

## [2026-12-30] 工程门禁与规则 — 文件规模、集中测试目录、文档豁免与路由契约门禁精准松绑

- 需求/业务域编号：DEV-RULES-TUNING-001（全仓 6 项文件组织与自动化门禁精准优化，不涉及业务功能代码变更）。
- 变更范围：
  1. 单目录 20 文件上限精准收敛（`server/tests/validation/check-code-limits.go`）：新增 `shouldEnforceDirFileLimit`，仅对 `pkg/**`、`data/{default,product}/<subpkg>`、`services/{admin,api,common}/{api/v1,internal/{biz,repository,server}}/<subpkg>` 与 `services/worker/{consumer,relay,purge}` 强制校验单目录 ≤ 20 个手写 `.go` 文件，放开 `model`/`conf`/`cmd`/`migrations` 与顶层平铺目录及 `services/worker/consumer/handlers`、`services/worker/internal/worker`；单文件 700 行、杂物桶禁令、函数行数/参数/嵌套红线维持不变。
  2. 集中式 `tests/` 目录扩展（`check-provider-boundaries.mjs` & `check-import-boundaries.go`）：继续严禁业务源码目录散落 `*_test.go`，将合法测试位置扩展为 `server/tests/` 与 `server/services/{admin,api,common,worker}/tests/` 共 5 个集中目录，并对集中测试包豁免生产依赖方向限制，支持各服务直接测试 `internal/` 包。
  3. 声明式路由与前端 SDK 纯类型上限松绑（`check-code-limits.go`、`check-contract.go`、`check-handler-conventions.go`、`check-frontend-limits.mjs`）：`services/{admin,api,common}/api/router*.go` 豁免单函数 120 行限制；契约与路由审计门禁支持按文件名排序合并扫描 `router*.go`，受保护路由函数支持 `registerRequiredAuth*` / `registerPlatformAuth*` / `registerProductScopedAuth*` 前缀匹配，管理端公开路由支持 `registerPublic*` 前缀豁免写审计；前端 `packages/api-client/src/types.ts` 及 `types/*.ts` 豁免单文件 800 行上限。
  4. 目录 `README.md` 精准豁免（`check-docs.mjs`）：核心代码包与业务模块仍强制维护中文 `README.md`，自动豁免 `.github`/`.githooks`/`scripts`/`templates`/`third_party`/`server/{migrations,deploy,tests}`/`server/services/*/tests` 子树及 `tests`/`assets`/`styles`/`icons`/`types`/`enums`/`generated`/`public`/`__snapshots__` 自解释目录。
  5. OpenAPI 与 Gin 路由契约增强（`check-contract.go`）：将 `:id -> {id}` 升级为正则 `:([A-Za-z][A-Za-z0-9_]*) -> {$1}` 通用语义化路径参数映射，并兼容 `/open/v1` 前缀路由与 `open`/`openV1` 路由组自动补齐。
  6. 规范文档同步：同步更新 `AGENTS.md`（并取消 `.vue` `<script setup> > 150 行` 强制按语法分类排序要求）、`OPS_DEVELOPMENT_RULES.md`、`docs/AI_PITFALLS.md`、`server/tests/validation/README.md`、`docs/00_project_map.md` 与本文件。
- API/数据/权限/消息影响：无数据库迁移、无 OpenAPI 契约变更、无业务接口/权限码/MQ 拓扑变动。
- 验证：已在系统临时目录完成全部改写门禁的正负向场景回归（覆盖 `model` 超 20 文件放行 vs `pkg/sms` 超 20 文件阻断、`pkg/sms/foo_test.go` 阻断 vs `server/services/admin/tests/foo_test.go` 放行、多 `router*.go` / 通用 `:code` 参数 / `/open/v1` 前缀转换、`types.ts` 豁免 800 行及 `README.md` 自解释目录豁免），并运行 `node scripts/validate.mjs` 全量 35 项门禁、`-race` 测试与双端构建全部通过。
- 流程日志与性能影响：零运行时代码变动，无日志与线上性能影响；静态门禁仍保持毫秒级执行。
- 风险和回滚：纯工程校验脚本与规范文档调整，不改变任何线上运行行为；如需回滚可直接还原本次提交涉及的 `server/tests/validation/*` 与文档文件。

## [2026-12-30] 工程治理与开发规则体系 — 全量开发规范升级、资金账务专项规则与前后端防漂移自动门禁落地

- 需求/业务域编号：DEV-RULES-GOVERNANCE-001（覆盖顶层规范 `AGENTS.md` / `OPS_DEVELOPMENT_RULES.md`、踩坑库 `docs/AI_PITFALLS.md`、专项领域规则 `docs/rules/`、跨平台校验入口 `scripts/validate.{mjs,ps1}` 及前后端代码与门禁）。
- 变更范围：
  1. 规则文档解耦与全面升级：重构 `AGENTS.md` 为高密度红线总纲（完整保留外部托管基础设施、无状态应用镜像构建与 `429` 状态码约束）、升级 `OPS_DEVELOPMENT_RULES.md` 为阶段门禁与四服务（含 `common`）/五工作队列/Atlas 版本化迁移/路由授权信任边界/公共封装优先/异步自愈三件套/`local-e2e-audit` 真机联调细则真源，消除两份文档的历史重复与过时描述。
  2. 专项领域规则与踩坑库扩充：新建 `docs/rules/README.md` 与 `docs/rules/payment-and-ledger.md`（固化定点整数金额与 `PointAmount`、两阶段资金状态机、幂等三件套与 `409 IDEMPOTENCY_KEY_CONFLICT`、`FOR UPDATE` 锁后二次查重、入站 Webhook `200`/`500` 二分与验签防重放、出站 Webhook SSRF 与禁 30x、密钥 `AES-256-GCM` + `hasXxx` 脱敏回显、异步三件套与高增长表分区/保留期治理）；在 `docs/AI_PITFALLS.md` 扩充第 9~14 条实战踩坑防呆铁律。
  3. 遗留代码统一收敛与缺陷消缺：`pkg/httpx/bind.go` 新增 `RequirePositivePathID`、`services/admin/api/v1/httpkit` 新增 `PermissionContextKey`（并同步包 `README.md` 与 `phase1_refactor_test.go` 回归单测），将 `admin`（`auth.go`、`payment_account.go`、`oauth_app.go`）与 `api`（`coupon.go`、`plan.go`、`user.go`）剩余裸字符串上下文键及手写 `ctx.Param("id")` 全量收口至公共常量与封装；补齐 Admin `SourcesPage.vue` 与 `usePlanCrudPage.ts` 中 `ElMessageBox.confirm` 对右上角关闭 `'close'` 的静默忽略。
  4. 新增两项自动化门禁与跨平台免 `task` 一键校验入口：新增作用域感知的 `server/tests/validation/check-handler-conventions.go`（拦截裸字符串上下文键、闭包与 Handler 手写 `:id`/`page`/`pageSize` 解析、API 单路由挂载 `requireAuth` 与 Admin 写路由漏挂 `auditAuth`）及花括号平衡解析的 `server/tests/validation/check-frontend-conventions.mjs`（拦截 `ElMessageBox` 漏包 `try/catch` 或漏静默处理 `'cancel'`/`'close'` 与产品作用域模块漏 `watch(currentProductKey)`），并接入 `Taskfile.yml`；新增 `scripts/validate.mjs`、`scripts/validate.ps1` 与 `.githooks/pre-commit` 自动回退逻辑，解决 Windows 开发机无 `go-task` CLI 时无法单命令执行全套门禁的痛点。
- API/数据/权限/消息影响：无数据库表结构、OpenAPI 契约、HTTP 响应错误码文案、权限码或 MQ 拓扑变更。
- 验证：直接运行新增的一键全量门禁 `powershell -ExecutionPolicy Bypass -File scripts/validate.ps1`（1:1 等效覆盖 `Taskfile.yml` 全部 `docs:check`、`server:check` 含新 `check-handler-conventions.go`、`wire:check`、`frontend:check` 含新 `check-frontend-conventions.mjs` 及双端格式/Lint/类型/契约/隔离/单测/构建、`go test -race -count=1 ./...`、`flow:check`、`perf:check`），全部通过。
- 流程日志与性能影响：无运行时日志事件名与性能路径变化；编译期与提交前静态门禁在毫秒级自动阻断上下文键拼写漂移、分页截断不一致与前端交互/产品切换遗漏。
- 风险和回滚：纯开发规范、门禁脚本与等价公共辅助函数收敛，运行时行为 100% 向后兼容；若需回滚可直接还原本次提交涉及的文档、脚本与微调代码文件，无任何外部状态依赖。

## [2026-12-30] 规则与架构 — 放开应用容器镜像构建、HTTP 状态码白名单新增 `429` 与补充 ADR 0006~0008

- 需求/业务域编号：RULES-UPDATE-001（阶段 0 商用化基线规则与架构决策冻结）。
- 变更范围：
  1. 规则与导航文档修订：更新 `AGENTS.md`、`OPS_DEVELOPMENT_RULES.md`、`README.md`、`server/README.md`、`server/deploy/README.md`、`server/docs/adr/README.md`、`docs/00_project_map.md`、`docs/AI_PITFALLS.md`、`docs/02_interface.md` 与 `server/docs/02-api-contract.md`；明确放开无状态前后端应用容器镜像构建与 Linux 测试服打包脚本，同时固化四条红线（PostgreSQL/Redis/RabbitMQ 全部外部托管严禁编排基础设施 Compose、严禁 MySQL 驱动、严禁进程或容器启动自动迁移、严禁真实 `config.yaml`/私钥入镜）；HTTP 状态码白名单正式扩展为 `200/201/202/400/401/403/404/409/429/500/503`（`429` 仅限 `RATE_LIMITED` / `QUOTA_EXCEEDED` 并携带 `Retry-After`）。
  2. 新增 3 份架构决策记录：`server/docs/adr/0006-rate-limiting.md`（Redis 原子限流 + 有界本地降级 + `429` 契约）、`server/docs/adr/0007-observability.md`（Prometheus `/metrics` + OpenTelemetry 追踪 + 企业微信群机器人告警）、`server/docs/adr/0008-docker-image-build.md`（应用容器镜像构建规范、`worker`/`migrate` 内置 `atlas` CLI 与测试服纯打包脚本边界）。
  3. 契约、门禁与 `429` 传输底座：`server/third_party/openapi/openapi.yaml` 新增 `components.responses.TooManyRequests`（含 `Retry-After` Header）并同步重生成 Admin / Web 双端 `generated.ts`；`server/tests/validation/check-postgres-architecture.mjs` 移出应用 `Dockerfile` 禁令并新增 Compose 编排拦截、Dockerfile 自动迁移/密钥拷贝检测与 `.dockerignore` 校验；`server/tests/validation/check-contract.go` 新增 OpenAPI 操作响应状态码白名单强校验；`server/pkg/httpx/response.go` 新增 `TooManyRequests` 辅助方法，`admin`/`api` 领域错误模型与传输层补充 `ErrorRateLimited -> 429` 映射及单元测试（`server/tests/unit/httpx_rate_limit_status_test.go`）。
- API/数据/权限/消息影响：OpenAPI 新增可复用 `TooManyRequests` 响应组件并重生成双端 SDK 类型；无既有接口破坏性变更、无数据库迁移、无权限码或 MQ 拓扑变更。
- 验证：本机未安装 `task` CLI，已逐项等效执行 `Taskfile.yml` 全部校验并全部通过——`check-docs`、`check-changelog`、`check-flow-logging`、`check-performance`、`check-go-format`、`go vet ./...`、`check-ent-schema`、`check-postgres-architecture`、`check-provider-boundaries`、`check-business-comments`、`check-code-limits`、`check-import-boundaries`、`check-contract`、`check-secrets`、`check-wire`、`go -C server test -race -count=1 ./tests/unit/... ./tests/contract/...`，以及 `check-frontend-limits` 与 Admin（60/60 单测）/ Web（46/46 单测）双端 `format:check`、`lint`、`typecheck`、`api:check`、`api:no-manual-request:check`、`isolation:check`、`test` 与 `build`。
- 流程日志与性能影响：无运行时热路径变更，新增 `httpx.TooManyRequests` 保持统一响应信封与 `ResponseCodeKey` 写入。
- 风险和回滚：本次仅更新规则、门禁、ADR 与 `429` 状态映射底座，未引入具体限流中间件或 Dockerfile，零业务回归风险；如需回滚可直接还原本次提交。

## [2026-12-30] 架构治理 — 全仓重度重复编码收敛与复制粘贴漂移缺陷修复（Phase 0~2 核心落地）

- 需求/业务域编号：CODE-DEDUP-GOVERNANCE-001（覆盖后端 `admin`/`api`/`common`/`worker`/`pkg`/`data` 与前端 `apps/admin`/`apps/web` 双端隔离应用）。
- 变更范围：
  1. Phase 0 缺陷修复：修正 `services/admin/api/v1/commerce/provider.go` 审计上下文键名由 `"audit.target_id"` 统一为 `"admin_audit_target_id"`（修复商业化 15 处写接口审计 `target_id` 丢失）；为 `services/admin/internal/server/auth.go` 补全 `ErrorUnavailable -> 503` 状态码映射；将 Worker `adapter_order.go` 与 `adapter_point.go` 统一接入 `resolveReadyProductTarget`/`resolveReadyProductDB` 规范错误映射；移除 Admin `ProductUsersPage.vue` 操作列重复渲染的第二个“积分”按钮；为 `PaymentAccountsPage.vue` 支付渠道 Tab 补充 `productStore.currentProductKey` 切换刷新监听；为 6 处 `ElMessageBox` 补齐取消静默处理。
  2. Phase 1 后端服务内低风险去重：新增 `pkg/httpx/bind.go`（`RequestID`/`ParsePathID`/`ParsePage` 含 100 上限截断/`ParseOptNonNegativeInt`/`ParseOptBool`/`PageResponse[T]`）、`pkg/httpmw/context_require.go`（`RequireProductContext`/`RequireUserPrincipal`）与 `services/admin/api/v1/httpkit/`（收口管理端唯一 `AuditTargetIDKey`、`WriteError`、`RequestMeta`、`CurrentPrincipal`、`WritePointBindError`），并在 `services/api/api/v1/` 全部必选路由落地替换（`RequireUserPrincipalWithMessage` 保留各接口既有 401 文案，`email`/`sms`/`order` 3 处可选登录场景维持原样）；在 `admin` 与 `api` 仓储包内分别收敛唯一 `OpenProductDB`/`openClientProductDB`；新增 `services/worker/internal/worker/product_runner.go` 统一 6 个清理任务与 `order_reconciler.go` 的 `forEachReadyProductDB` 与 `runBatchLoop`；在 `pkg/redisx/cache.go` 新增 `DeleteDetached` 并将 `admin` / `worker` 2 处积分配置手写缓存收敛至 `redisx.GetOrLoad`；补充 `server/tests/unit/phase1_refactor_test.go`（含商业化创建接口写入 `admin_audit_target_id` 键、分页截断与自定义 401 文案回归测试；审计中间件本身受 Go `internal` 规则限制未做端到端覆盖）。
  3. Phase 1 前端公共封装与 SDK 收敛：Admin `src/shared/` 新增 `useConfirmMutation.ts`（未传 `errorRef` 时兜底 `ElMessage.error`）、`number-input.ts`、`ProductContextBanner.vue`（全量替换 9 处产品未选告警横幅）、`AdminPagination.vue` 并扩展 `format.ts`（`formatMoneyCents`/`centsToYuan`），Admin SDK `oauth.ts` 统一复用 `appendQuery`；Web SDK 新增 `core/query.ts`（替换 4 模块手写 `URLSearchParams`）、`SessionManager.saveLoginSession`（收口 4 处登录双 Token 落盘）并在 `platform/memory.ts` 导出 `createFetchHttpClient` 供 `platform/browser.ts` 复用。
  4. Phase 2 组件与数据层收敛：后端 `data/product/setting.go` 使用泛型 `getJSONSetting[T]`/`saveJSONSetting` 收敛 4 组 JSONB 配置读写；`pkg/app/http.go` 新增 `RunWithSignal`（退出时保留 `defer cleanup()` 释放连接池）统一 3 个 HTTP 服务 `cmd/server/main.go`；Admin 落地 `PlanCrudPageShell.vue` 消除双套餐页 75%+ 镜像模板；Web 落地 `useHealthStatusView.ts` 与 `HomeSandboxPanel.vue`（沿用原有 `styles/{pc,mobile}/home.css` 保持零视觉变更）消除 PC/Mobile 首页双套克隆并补齐 Mobile 端短信登录、滑动拼图验证、刷新 Token 与退出登录能力。
  5. 本轮延后项（规划至下一迭代独立评估/推进）：Admin `useProductScopedQuery`、`commerce-status.ts`、剩余列表页 `AdminPagination` 与 `ElMessageBox` 迁移、Web `ProductSwitcherBar.vue`、后端 `withIdempotentProductTx`/`refund_tx`/Wire 公共 Provider 以及高风险 Phase 3（加密合并与支付/OTP 核心链路重构）。
- API/数据/权限/消息影响：无数据库表结构、OpenAPI 契约、权限码或 MQ 拓扑变更；修复 `admin` 鉴权中间件 `ErrorUnavailable` 由 500 改为正确返回 503。**分页行为变更**：原 Admin 平台接口（管理员/权限组/日志/产品等）与 API 用户端列表接口（我的优惠券/订单/会员授权/积分流水）在 `pageSize > 100` 时退回 20，现统一截断为 100（与 Admin 商业化接口及 OpenAPI `maximum: 100` 保持一致）；合法取值 `1~100` 行为不变。
- 验证：本机未安装 `task` CLI，已逐项运行全部前后端校验门禁——`check-docs`、`check-changelog`、`check-flow-logging`、`check-performance`、`check-secrets`、`check-frontend-limits`、`check-go-format`、`check-import-boundaries`、`check-code-limits`、`check-business-comments`、`check-provider-boundaries`、`check-contract`、`check-wire`、`check-ent-schema`、`check-postgres-architecture`、`go vet ./...`、`go test -race -count=1 ./tests/unit/... ./tests/contract/...`，以及 Admin/Web 双端 `check-isolation`、`check-sdk`、`check-openapi`、`check-no-manual-request`/`check-no-manual-api`、`format`、`lint`、`typecheck`、`test` 与 `build`；全部通过。
- 流程日志与性能影响：保持全部结构化流程日志事件名不变；`admin` 与 `worker` 积分配置查询改走 `redisx.GetOrLoad` 获得内置 singleflight 防击穿保护。
- 风险和回滚：除上述分页超限截断统一外，封装保持既有接口、401 文案、日志事件与前端视觉向后兼容，可按阶段独立回滚。

## [2026-12-30] 会员积分 — P0+P1+P2 全量增强（后台核减/操作单排障、套餐双桶、两阶段预冻结、跨年分页、注销清零与 180 天容量治理）

- 需求/业务域编号：MEMBER-POINTS-001（详见 `docs/features/member-points.md`）。
- 变更范围：
  1. 产品子库增量迁移（`20261230000001_enhance_member_points.sql`，`ProductSchemaVersion = "20261230000001"`）：`user_points` 新增桶级预冻结列 `frozen_centi`（`CHECK (frozen_centi >= 0 AND frozen_centi <= balance_centi)`）及 180 天死批次部分索引；`user_point_ops` 新增 `swap_perm_pending_centi`（跨桶垫扣永久分待置换余额）、放宽 `settle=0` 约束及查询/清理索引；同步更新 Ent Schema 与共享模型（新增 `PointBizAdminDeduct=9`、`PointBizUserCancel=10`、`PointOpTypeFreeze/Settle/Unfreeze=4/5/6`、`PointOpStatusFrozen/Cancelled=4/5` 与 `PointsPlanInfo.BonusExpireDays`）。
  2. P0 运营闭环与套餐双桶：Admin 新增独立高危权限 `product.points.deduct` 与 `POST /admin/v1/point-deductions`（默认严格拦截，支持 `allowPartial` 扣尽净可用积分至 0）、`GET /admin/v1/point-ops` 操作单多维排障、`POST /admin/v1/point-ops/:id/requeue` 滞留单重推，以及 `GET /admin/v1/product-users/:id/points` 分页批次查询；订单履约支持积分套餐基础分与赠送分独立有效期拆桶入账（`order_paid` + `order_bonus`）；Admin 积分页拆分为高内聚子组件（新增操作单监控 Tab、核减弹窗、用户页“积分”一键跳转），Web 商业化沙盒接入 `PointsSandboxCard.vue` 个人积分与跨年流水看板。
  3. P1 账务与体验增强：C 端 `GET /api/v1/users/me/point-logs` 支持 `[Y, Y-1]` 相邻双年表分段偏移无缝跨年分页；账号注销 `CancelUserWithLog` 同事务取消冻结、清零有效积分记 `biz_type=10` 流水并写入 `points_snapshot` 备份且失效积分缓存；订单退款跨桶垫扣永久分后，原临时桶消费取消回退时自动优先置换归还用户永久桶；新增 `POST /api/v1/points/{freeze,settle,unfreeze}` 两阶段桶级预冻结/按实消耗结算/取消解冻能力（支持 0 消耗结算、冻结期过期临时桶不复活、结算实扣单支持原路回退）。
  4. P2 容量治理与可观测性：新增 `worker.housekeeping.tasks.point_history`（默认 24h 超时僵尸冻结自动解冻 + 180 天终态 `user_point_ops` 与死批次 `user_points` 分批物理清理，永久行/活动行/未结清退单欠额受保护）；`pkg/observability/metrics.go` 新增 5 项积分运行指标并完成 API/Worker 埋点。
- API/数据/权限/消息影响：新增 6 条 OpenAPI 接口（Admin 3 条、API 3 条）、1 个管理权限码（`product.points.deduct`）与 1 个产品库增量迁移（`20261230000001`）；重新生成双端 Wire 与 `@project/api-client`。
- 验证：已通过后端静态门禁、`-race` 单元与契约测试、本地 PostgreSQL 真实迁移（`20261230000001`）与 18/18 项真实数据库集成测试，以及 Admin / Web 双前端 `format:check`、`lint`、`typecheck`、`api:check`、`isolation:check`、`check-frontend-limits`、`test` 与 `build`。
- 流程日志与性能影响：跨年分段分页命中单年表 `(user_id, created_at DESC)` 索引避免 `UNION ALL` 重排；180 天死批次清理命中部分索引 `idx_user_points_purge_inactive`；Admin 批次查询改为分页消除老用户死批次全量拉取。
- 风险和回滚：纯增量非破坏性字段与索引演进，存量套餐与历史接口 100% 向后兼容；若需回滚代码，关闭新增路由与 `point_history` 任务开关即可。

## [2026-12-29] 会员积分 — 支持 2 位小数定点存储、永久/临时/活动池、按年自动分表与独立队列幂等扣退

- 需求/业务域编号：MEMBER-POINTS-001（详见 `docs/features/member-points.md`）。
- 变更范围：
  1. 2 位小数零浮点误差底座：新增 `server/model/point.go`（内置 `PointAmount` 定点整数 `BIGINT × 100`，`1 = 0.01` 积分，超 2 位小数明确拒绝返回 `400 INVALID_POINTS_PRECISION`，以及积分领域枚举与活动封顶续期算法）；无缝升级 `plan.go`（存量 `plans.plan_info` JSONB 零迁移兼容 2 位小数）与 `product_setting.go`（新增 `settings.points` 活动积分上限与有效天数）。
  2. 产品子库分区/独立分表模型与双库幂等清理：新增主库迁移 `20261229000001_index_processed_messages.sql` 与产品库迁移 `20261229000001_add_member_points.sql`（`ProductSchemaVersion = "20261229000001"`），落地 `user_points`（按 `user_id` Hash 20 分区 `user_points_p00~p19`，永久单行+活动单行+普通临时多批次，全路径 `1/20` 单分区裁剪）、`user_point_ops`（`idempotency_key` 全表唯一约束与 `0.01` 粒度 `allocations` 拆桶快照，异参或跨类型复用返回 `409 IDEMPOTENCY_KEY_CONFLICT`）、`user_point_logs_<YYYY>`（顶层按年独立物理分表，建库及每日 `log_partitions` 任务自动预建当年与明年独立表 + 写入前非事务建表双保险）；无损在线升级 `user_coupons` 为按 `user_id` Hash 20 分区 `user_coupons_p00~p19`；新增双库 `processed_messages` 索引与 Worker `housekeeping.tasks.processed_messages` 30 天保留期定时分批清理任务。
  3. 独立 `points` 队列与核心账本引擎：扩展 `pkg/messaging` 独立工作队列 `{prefix}.points.worker`（绑定 `points.shared.#`，路由键预留 `points.<shared|dedicated>.<productKey>.operation.requested`）与 `httpmw.RequireInternalSysKey()` 守卫；新增 `data/product/point/` 子包实现 FEFO（先临时按 `expire_at ASC, id ASC` 后永久）拆桶扣减、精准原路回退（支持全额与逆序部分回退）、活动积分上限封顶/过期先清零防复活/增分续期、订单支付/退款业务级 `user_point_ops` 幂等防重、跨期退款守恒与反套利欠额追偿、`WithTx` 外层 `23505` 冲突回查；Worker 接入积分消费者（活动配置按需懒加载 + Redis 5 分钟缓存、不可恢复单据直接收敛）、每日 `point_expiration`（`FOR UPDATE SKIP LOCKED` + 批量失效用户缓存）与 60s 滞留单自愈。
  4. 前后端全链路与 OpenAPI：同步 `openapi.yaml` 11 条积分接口（`GET /api/v1/points/ops` 凭全表唯一 `idempotencyKey` 即可查询，`opType` 为可选过滤参数）、新增 `product.points.{read,grant}` 权限并重生成四服务 Wire 与双端 `@project/api-client`；Admin 新增 `/points` 会员积分管理页（含用户批次状态列与空值防护）并开放套餐表单 2 位小数输入，Web SDK 新增 `point` 模块。
- API/数据/权限/消息影响：产品子库新增 3 张表与 1 个版本化迁移；新增独立 `{prefix}.points.worker` 队列；新增 11 条 OpenAPI 接口（扣/退/发积分写接口仅限 `sysKey` 调用）与 2 个管理权限码。
- 验证：本机未安装 `task` CLI，已逐项等效执行 `Taskfile.yml` 全套门禁并全部通过——包括 Ent 生成（14 模型）、Atlas 哈希校验、`wire` 四服务生成与校验、全部文档/日志/格式/注释/规模/导入边界/契约/密钥/流程日志/性能门禁、`go -C server vet ./...`、`go -C server test -race -count=1 ./...`（含新增 `member_points_test.go`）、`check-frontend-limits.mjs`，以及 `frontend/apps/admin` 与 `frontend/apps/web` 全套 `format:check`/`lint`/`typecheck`/`api:check`/`api:no-manual-request:check`/`isolation:check`/`test`/`build`；未执行真实外部 PostgreSQL/RabbitMQ 集成测试（待本地联调或部署环境执行 `migration:run` 后验证）。
- 流程日志与性能影响：FEFO 选桶命中部分索引 `idx_user_points_deduct_order`；API 侧通过单用户锚点行锁 + 在途待扣额预占杜绝高并发超扣；积分流水按年原生分区裁剪避免全表膨胀。
- 风险和回滚：纯增量表与队列扩展，存量套餐 JSONB 100% 向后兼容；若需回滚代码，停用新路由与 Worker 处理器即可，不破坏既有表结构。

## [2026-12-29] 后端路由架构 — 三服务路由按授权信任边界分层重构与契约门禁升级

- 需求/业务域编号：ROUTE-AUTH-BOUNDARY-001（详见 `server/docs/architecture.md` 与 `server/services/{api,admin,common}/api/README.md`）。
- 变更范围：
  1. 公共鉴权中间件增强：`server/pkg/httpmw/user_auth.go` 为 `OptionalUserAuthMiddleware` 新增零 IO 的 `InternalOnlyHandler()`，面向公开路由完全忽略客户端残留/过期 `Bearer` Token（不查 Redis、不污染 `ClientTokenInvalid` 指标），同时保留内部 `sysKey` 禁止路由 `403` 拦截审计与 `SkipCrypto` 豁免能力。
  2. 三服务路由高内聚拆分：
     - `services/api/api/router.go` 拆分为 `registerSystemPublicRoutes`、`registerPublicRoutes`（14 条无需用户授权）、`registerOptionalAuthRoutes`（7 条可选授权）、`registerRequiredAuthRoutes`（21 条必须授权，组级统一前置 `RequireUserAuth` 且位于 `CryptoTransport` 之前，删除 21 处行内重复 `requireAuth`）；
     - `services/admin/api/router.go` 按零信任边界拆分为 `registerPublicRoutes`、`registerPlatformAuthRoutes`、`registerProductScopedAuthRoutes`，引入 `RouteMiddlewares.auditAuth` 消除 40+ 处写路由权限码双写，并统一全模块 `nil` 防护；
     - `services/common/api/router.go` 按外部信任边界拆分为 `registerHealthRoutes`、`registerPublicPageRoutes`、`registerWebhookRoutes`。
  3. 契约门禁与边界测试：升级 `server/tests/validation/check-contract.go` 按注册函数语义自动核验 OpenAPI `security` 与 `x-permission`（兼容 `auditAuth` 提取）；新增 `server/tests/contract/api_routes_test.go` 覆盖 `api` 公开/可选/必登三态鉴权边界与 `common` 路由注册完整性测试。
- API/数据/权限/消息影响：零对外路径、状态码、OpenAPI 契约与前端 SDK 破坏性变更，无数据库与 MQ 改动。
- 验证：本机未安装 `task` CLI，已逐项等效执行全套文档与后端门禁（`check-docs`/`check-changelog`/`check-wire`/`check-flow-logging`/`check-performance`/`check-go-format`/`go vet`/`check-ent-schema`/`check-postgres-architecture`/`check-provider-boundaries`/`check-business-comments`/`check-code-limits`/`check-import-boundaries`/`check-contract`/`check-secrets`）、`go -C server test -race -count=1 ./tests/unit/... ./tests/contract/...`、`go -C server test ./...` 及双端 `api:check` 全部通过；未执行前端全量 lint/build（本次无前端代码改动）。
- 流程日志与性能影响：消除用户端公开接口携带过期 `Bearer` Token 时的无效 JWT 验签与指标噪声；必登接口在 10MB 传输加密包体解密前提前 `401` 拦截，降低未授权请求 CPU 开销。
- 风险和回滚：所有对外路由路径、HTTP 方法、响应信封与 OpenAPI `security` 保持 100% 兼容，风险极低；若需回滚，直接还原 `pkg/httpmw/user_auth.go`、三服务 `api/router.go`（及 `api/internal/server/server.go`）与 `check-contract.go` 即可，无数据库或队列状态迁移依赖。

## [2026-12-28] 支付与公共网关 — 持久化 pay_seq、商户号/商户订单号快照、重复付款复制建单与退款/网关架构收敛

- 需求/业务域编号：PAYMENT-WECHAT-V3-002（详见 `docs/features/wechat-payment.md` 与 `server/docs/domains/commerce/README.md`）。
- 变更范围：
  1. 产品子库迁移 `20261228000002_add_pay_seq_trade_snapshot_duplicate.sql`（`ProductSchemaVersion = "20261228000002"`）：`temp_orders` 新增 `pay_seq` 持久化切端重拉序号（替代 Redis 序号键）；`orders` 新增 `pay_mch_id`（收款商户号快照）、`channel_out_trade_no`（实际提交给渠道的商户订单号，历史单回填为主单号）与 `duplicate_of_order_no`（重复付款来源订单号），新增 `(pay_channel, channel_trade_no)` 唯一部分索引（迁移前置冲突检查）及检索部分索引。
  2. 重复付款策略升级：取消跨渠道自动退款，改为按 `(pay_channel, channel_trade_no)` 幂等判重后锁原单复制生成一笔新的独立正式订单（清空优惠券绑定、按第二笔付款写入渠道/商户号/流水/金额），同样正常履约并回调业务子系统（载荷携带 `duplicateOfOrderNo`/`payMchId`/`channelOutTradeNo`），由后台按普通订单手动退款。
  3. 网关抽象与安全加固：`paygateway.Gateway` 新增 `ExternalOrderNo`（微信 `W{seq}` / 支付宝 `A{seq}`）、`InternalOrderNo`、`EncodeCallbackContext`/`DecodeCallbackContext` 及统一 `RenderNotifyURL`；`AccountCredentials` 拆分为 `Alipay`/`Wechat` 子结构；微信回调新增 `Wechatpay-Timestamp`（±5 分钟）防重放与 `mchid`/`appid` 一致性校验；新增仅非生产环境生效的 `payment.wechat_api_base` 配置。
  4. 退款链路与性能收敛：退款优先 `channel_trade_no` 兜底 `channel_out_trade_no`（均空则拒绝提示先同步状态）；微信 `CLOSED`/`ABNORMAL` 异步退款通知与 Worker 查单均自动原子回滚订单至已支付允许重退；Worker `ListProcessingBetween` 将 7 天窗口下推至 PostgreSQL 且校验 `MarkRefunded` 影响行数严格幂等；`api` 合并渠道拉起函数并改为定向查询 `oauth_apps` + 5 分钟 Redis 读缓存；`common` 抽离 `webhook_settle.go` 消除渠道重复逻辑；Admin 订单页新增实付商户单号/收款商户号/仅重复付款筛选与来源/衍生单跳转。
  5. 并发与边界加固：`settleDuplicatePaymentTx` 在获取原单 `FOR UPDATE` 行锁后二次按 `(pay_channel, channel_trade_no)` 幂等查重，消除并发重复付款回调撞击唯一约束导致的 PostgreSQL 事务中止；`settleVerifiedRefund` 区分 `ErrOrderRefundNotFound`（返回 200 避免无效重试）与瞬时数据库故障（返回 500 触发渠道重试），且回滚告警日志记录实际派生订单号；`OrderUsecase` 构造期复用 `oauthx.SecretCipher`。
- API/数据/权限/消息影响：产品子库新增 1 个版本化迁移；OpenAPI `AdminOrder` 新增 `payMchId`/`channelOutTradeNo`/`duplicateOfOrderNo`/`derivedOrderNos` 字段。
- 验证：重新生成 Ent、Atlas 校验和、4 服务 Wire 与双端 `@project/api-client`，补齐防重放、`mchid` 校验、支付宝/微信子单号与 `REFUND.ABNORMAL` 失败回滚单测，运行全套后端门禁、`-race` 测试及双端前端构建。
- 流程日志与性能影响：消除 `oauth_apps` 全表扫描与退款对账历史卡单饥饿问题；重复付款建单记录 `WARN` 日志 `order.duplicate_payment_order_created`。

## [2026-12-28] 支付与公共网关 — 微信支付 APIv3 全链路接入与双验签模式支持

- 需求/业务域编号：PAYMENT-WECHAT-V3-001（详见 `docs/features/wechat-payment.md`）。
- 变更范围：
  1. 共享模型与加解密扩展（0 DDL）：扩展 `server/model/payment_account.go`、`pkg/paygateway/gateway.go` 与 `crypto.go`，支持微信支付公钥 ID/密文、平台证书密文、公众号/小程序 Secret 密文、5 端形态校验（`jsapi`/`h5`/`miniapp`/`app`/`qr`）与 HMAC-SHA256 签名的收银台 OAuth `state` 编解码。
  2. 原生微信 APIv3 网关驱动：新增 `server/pkg/paygateway/wechat/`（`client_cache.go`/`gateway.go`/`notify.go`/`openid.go`），零第三方后台协程泄漏，兼容新商户 `PUB_KEY_ID_` 微信支付公钥模式与老商户 `/v3/certificates` 平台证书自动拉取缓存模式，内置 `AEAD_AES_256_GCM` 通知解密、`EncodeOutTradeNo`/`DecodeOrderNo` 切端防单号冲突及 `8s` RPC 硬超时。
  3. 四服务全链路与公共收银台：`services/common` 接入微信 JSON 协议支付/退款异步回调（新增无查询串 `POST /webhooks/:provider/refund-notify/:account_code/:product_id`）、激活 `GET /oauth/wechat/callback` 防开放重定向静默回跳桥并升级 `checkout.html` 支持微信内 `WeixinJSBridge` 与手机浏览器 `H5`；`services/api` 打通微信 5 端拉起、`openid` 换取（Secret 留空自动回退主库 `oauth_apps` 与已绑定 `user_oauth_bindings`）与子单号查单；`services/admin` 与 `services/worker` 注册微信驱动并补充 7 天异步退款对账下界。
  4. OpenAPI 与管理后台：同步 `openapi.yaml` 并重新生成双端 `@project/api-client`；Admin `/payment-accounts` 开放微信支付账号双模式表单与产品级微信渠道设置，套餐表单升级微信收单账号下拉选择器。
- API/数据/权限/消息影响：零新增数据库表与迁移；扩展 `AdminPaymentAccount`、`OrderCheckoutSummary`、`OrderPayInitiateResult` 响应字段及 `common` 退款回调路径段路由。
- 验证：新增 `TestWechatGatewayFullLifecycleAndDualVerify` 本地 RSA/AEAD-GCM 全闭环单测，运行四服务 Wire 生成、全套后端静态/边界/注释/代码规模/契约/文档/密钥门禁、`-race` 单元测试及双端前端类型检查、Lint、单测与生产构建。
- 流程日志与性能影响：微信凭据与平台证书按指纹有界缓存（128 上限 / 6 小时 TTL）与 8 秒硬超时；退款回调路径段携带 `:product_id` 实现零查表 O(1) 路由产品子库。

## [2026-12-28] 支付与公共网关 — common 架构治理、轻量公共收银台与支付宝全链路接入

- 需求/业务域编号：PAYMENT-ALIPAY-COMMON-001（详见 `docs/features/alipay-payment.md`）。
- 变更范围：
  1. 后端 `common` 架构治理：将原 `server/services/common` 中的共享 HTTP 中间件与 `batch/` 整体下沉至 `server/pkg/httpmw/`；按 `services/api` 标准单向分层重建独立第 4 常驻服务 `server/services/common`（默认 `:8002`，Wire 组合根），同步升级 `check-import-boundaries.go`、`check-provider-boundaries.mjs`、`check-wire.mjs` 与 `Taskfile.yml`。
  2. 双库模型与三级支付配置化：主库新增 `payment_accounts`（Atlas 迁移 `20261228000001_add_payment_accounts.sql`，兼容支付宝普通公钥/证书双模式及微信一商户多 AppID），AES-256-GCM 加密存储私钥与证书并级联失效 Redis 缓存；产品子库 `settings` 新增 `payment_channels`，`temp_orders`/`orders`/`order_refunds` 迁移新增 `pay_account_id`（`temp_orders` 同步记录 `last_pay_channel`/`last_trade_type`，`ProductSchemaVersion = "20261228000001"`）。
  3. 统一支付网关与支付宝驱动：扩展 `pkg/paygateway.Gateway` 补齐 `QueryPay`/`ClosePay`/`QueryRefund`，新增 `pkg/paygateway/crypto.go`（AES-GCM 凭证加解密与免登 HMAC `PayToken`）与 `pkg/paygateway/alipay/`（`smartwalle/alipay/v3` 驱动，支持 `page`/`wap`/`app`/`qr` 4 端、`expire_at - 5m` 安全拉起窗、RSA2 验签、主动查单与退款）。
  4. 四服务业务闭环与轻量支付页：`services/api` 创单自动签发 `payToken` 与 `checkoutUrl`，新增 `GET /api/v1/orders/checkout`、统一 `POST /api/v1/orders/pay/initiate`（含 `OrderPayLock`、切渠道关旧单、`oauthCode` 预留）与 `POST /api/v1/orders/pay/sync`；`services/common` 通过 Go `embed.FS` 直出轻量收银台 `GET /pay/:product_key/:order_no`（固定 `referrer=origin`、微信 WebView 引导、可见态阶梯轮询）并承接 `POST /webhooks/:provider/notify(/:account_code)` 及 `refund-notify`（含跨渠道重复付款告警与自动原路退回）；`services/admin` 新增全局支付账号池 CRUD、产品支付渠道配置与支付宝原路退款；`services/worker` 扩展 `orderReconciler` 定时对账自愈三方退款中订单。
  5. OpenAPI 与双端前端：更新 `openapi.yaml` 并重新生成双端 `generated.ts`；Admin 新增 `/payment-accounts` 支付账号与产品渠道管理页、套餐表单支付宝账号下拉选择器及临时单「同步支付状态」补偿入口（`POST /admin/v1/temp-orders/:id/sync-pay`）；Web SDK 与 `/commerce` 沙盒补齐收银台一键跳转入口。
  6. 资金安全与生产可用性加固：Admin 退款升级为两阶段状态机（先置 `2=退款中`，三方明确失败时原子回滚至 `1=已支付` 并标退款单 `3=失败` 支持重试，异步/对账确认后统一推进至 `3=已退款`）；`pkg/httpmw` 自动将 `url_vars.{common_url,web_url}` Origin 合入 CORS 白名单并允许 3 个免登收银台接口直通 `crypto.mode=required`；对 `returnUrl` 做 `http(s)://` 双重白名单防 XSS（二维码渲染职责完全归属子系统前端，公共收银台不暴露后端二维码接口）；`api` 与 `common` 补齐 `payment_accounts`/`payment_channels` 5 分钟 Redis 读穿缓存，支付宝 SDK 强制配置 8 秒 HTTP 与 RPC 超时。
- API/数据/权限/消息影响：新增 4 个平台权限 `system.payment-account.{read,create,update,delete}`，新增主库 `payment_accounts` 表与产品子库订单表 `pay_account_id` 列，新增 10 个 OpenAPI 接口与 `common` 服务 Webhook/支付页路由。
- 验证：执行双库 Atlas 迁移哈希与校验、4 服务 Wire 生成、全套后端静态/边界/注释/代码规模/契约/文档门禁、`-race` 单元测试（含本地 RSA2 支付宝验签单测）、双端前端格式化/Lint/TypeScript/单测/生产构建，以及本地四服务真实联调测试（当前环境未安装全局 `task` CLI，已逐项等效执行全部底层命令）。
- 流程日志与性能影响：回调路由携带 `:account_code` 实现 O(1) 定位账号密钥；支付宝 SDK 客户端按凭证指纹内存缓存避免重复解析私钥；收银台采用可见态阶梯轮询避免闲置标签页消耗查单配额。

## [2026-12-28] 订单、优惠券与会员支付 — 垂直子包拆分、统一支付策略层、Worker 自愈巡检与高频缓存优化

- 需求/业务域编号：ORDER-COUPON-MEMBERSHIP-003（架构演进与规范收尾）。
- 变更范围：
  1. 垂直子包拆分解除 20 文件上限：将 `services/admin/internal/{repository,biz}/{coupon,membership,order}.go` 与 `services/api/internal/biz/{coupon,membership,order}.go` 迁入独立 `commerce/` 子包（配套中文 `README.md` 与 Wire `ProviderSet`），将 Admin `repository`（20→17）、Admin `biz`（19→16）与 API `biz`（17→14）文件水位降至安全区间。
  2. 统一支付/退款通道策略层：新增 `server/pkg/paygateway/{gateway,coupon}.go`，抽象 `Gateway` 接口与 `Registry` 路由器，内置 `CouponFreeGateway`（`PayChannelCoupon=1`）并接入 Admin/API 订单用例，为后续扩展微信/支付宝/Apple IAP 解耦支付状态机。
  3. Worker 自动自愈与无延迟插件兜底：在 `data/product/order` 新增 `ListStuckPendingFulfill` 与 `ListDueCallbacks`，并在 `services/worker/internal/worker/order_reconciler.go` 实现每 60 秒周期自愈协程，自动补发极端崩溃滞留的待履约订单及到期未重试外部回调任务。
  4. 高频读缓存与文档/索引同步：为 `GET /api/v1/coupons` 增加 60s 短 TTL Redis 缓存（`rediskeys.PublicCoupons`）及后台写操作主动失效；兼容历史非分区表 `partitions.go`（检查 `relkind = 'p'`）；对齐 `orders`（`paid_at DESC`）与 `user_coupons`（`expire_at ASC`）复合索引消除内存 `Sort`；补齐 `docs/01_requirements.md` 与 `docs/00_project_map.md` 索引。
- API/数据/权限/消息影响：无破坏性 API 变更，无新增数据表。
- 验证：新增 `TestPayGatewayRegistryAndCouponFreeGateway`，执行 `wire` 重新生成、全部后端静态/目录/注释/规模/导入图/契约门禁及 `-race` 单元测试（当前环境未安装全局 `task` CLI，已等效执行全部底层命令）。
- 流程日志与性能影响：公开领券接口经 Redis 60s 缓存显著降低产品子库读压力；订单与可用优惠券列表实测纯 `Index Scan`（零 `Sort`），Worker 周期自愈保障跨库最终一致性。

## [2026-12-25] 订单、优惠券与会员支付 — 架构加固、强类型契约与前后端全栈闭环

- 需求/业务域编号：ORDER-COUPON-MEMBERSHIP-002（补充加固与全栈前端交付，见 `server/docs/domains/commerce/README.md` 与 `frontend/docs/domains/commerce/README.md`）。
- 变更范围：
  1. 后端事务与并发安全加固：`order_callbacks.CreateOrGet` 改用 PostgreSQL `ON CONFLICT DO NOTHING` 消除 `WithTx` 内 `25P02` 事务中止隐患；消除 Worker 履约/退款事务内吞错逻辑；`orders.MergeParamsByOrderNo` 回调写回包裹 `db.WithTx` 激活 `FOR UPDATE` 行锁；领券/兑券引入 `Redis 用户级锁 + coupons 行锁 (FOR UPDATE)` 双防线；`pkg/webhook` 复用全局连接池、禁止 30x 重定向并在非 `dev` 环境于 `DialContext` 层拦截环回/私网/云元数据 IP；全局回调 `signSecret` 改为脱敏回显（新增 `hasSignSecret`）且掩码/留空自动保留原密钥；新增 `POST /admin/v1/orders/:id/retry-fulfill` 滞留单手动重推补偿接口；渠道购买转化 `buy` 补齐 `source_event_logs` UV 去重；收敛 `RecalculateFromGrants` 与 `openAdminProductDB`/`openClientProductDB` 重复代码；新增 `server/tests/unit/commerce_services_test.go`。
  2. OpenAPI 强类型与前后端全栈交付：为全部 34 个电商接口补齐强类型 Response Schema 并重新生成双端 `generated.ts`；封装双端 `@project/api-client` 的 `coupon`、`membership`、`order` 模块；落地 Admin 后台 `/coupons`、`/membership-grants`、`/orders` 管理页面与 Web 端 `/commerce`（PC + Mobile）联调沙盒；同步 `config.example.yaml` 的 `temp_orders` 配置。
- API/数据/权限/消息影响：新增 `POST /admin/v1/orders/:id/retry-fulfill`（权限 `product.order.refund`）；`AdminPaymentCallbackSetting` 新增 `hasSignSecret` 字段；无新增数据表。
- 验证：执行全套后端静态/边界/注释/代码规模/契约/Wire 门禁、`-race` 单测，以及双端前端格式化、Lint、TypeScript、契约、物理隔离、单元测试与生产构建（当前环境未安装 `task` CLI，已逐项等效执行底层命令）。
- 流程日志与性能影响：Webhook 改为长连接池复用显著降低高并发回调端口开销；渠道 `buy` 事件同步写入设备明细实现完整 PV/UV 转化漏斗。

## [2026-12-25] 订单、优惠券、会员套餐授权与支付退款中心 — 单套餐改价收单、优惠券/0元免付统一队列、会员双态版本授权回收与异步回调通知

- 需求/业务域编号：ORDER-COUPON-MEMBERSHIP-001（完整规格落盘于 `docs/features/order-coupon-membership-payment.md`）。
- 变更范围：
  1. 共享领域模型与产品子库 10 表数据底座（`server/model/{product,product_setting,plan,coupon,membership,order}.go`、`server/data/product/{ent/schema/*,data.go,plan.go,setting.go}`、`server/data/product/{coupon,membership,order}/`、`server/migrations/product/20261225000003_add_orders_coupons_memberships.sql`、`server/pkg/redisx/keys/commerce.go`、`server/pkg/webhook/`）：`plans` 新增 `allow_custom_price` 与会员版本数字枚举（`1=标准, 2=高级, 3=超级, 4=旗舰`）；`settings` 新增 `payment_callback` 全局统一支付/退款回调配置；新增产品子库 10 张表（`coupons`、`user_coupons`、`coupon_usages`、`user_memberships`、`membership_grants`、`temp_orders`、`orders`、`order_extras`、`order_refunds`、`order_callbacks`），`ProductSchemaVersion` 升级至 `"20261225000003"`；实现未支付仅写 `temp_orders`、支付转正拆写 `orders + order_extras`（零未付孤儿数据）及 3 天未付清理连带优惠券失效不回退。
  2. 管理端与用户端分层接口（`server/services/admin/{model/{permissions,coupon,membership,order}.go,internal/{repository,biz}/{coupon,membership,order}.go,api/v1/commerce/,api/router.go,cmd/server/wire.go}`、`server/services/api/{model/{coupon,membership,order}.go,internal/{repository,biz}/{coupon,membership,order}.go,api/v1/{coupon,membership,order,user}.go,api/router.go,cmd/server/wire.go}`）：Admin 新增 11 个 `product.{coupon,membership,order}.*` 权限码及优惠券 CRUD/统计/定向派发/单张作废/使用记录、会员状态与管理员手动授权撤销、订单/临时单/退款单查询、后台整单退款、全局回调设置与回调监控重推接口；API 新增公开领券、兑换码领券、我的优惠券、`/users/me` 轻量会员摘要与惰性跨版本降级刷新、单套餐试算与创建临时单（`sysKey` 在 `allow_custom_price=true` 时可自定义改价与单笔覆盖回调地址，`clientRequestId` 防连点幂等）、优惠券/0元统一免付确认及查单接口。
  3. 统一支付/退款异步队列与 3 天未付清理（`server/pkg/messaging/event.go`、`server/services/worker/consumer/handlers/{order_paid,order_refunded,order_callback}.go`、`server/services/worker/internal/worker/{adapter_order,purge_temp_orders,application}.go`）：新增 `product.order.paid`、`product.order.refunded`、`product.order.callback_requested` 事件及幂等处理器，完成异步会员版本授权、按 `order_extras.source_id` 记渠道购买统计、退款精准回收会员授权（含永久退回定期）+ 优惠券原路退回、带 HMAC-SHA256 签名与 5 秒超时校验的外部 HTTP 回调（失败阶梯延迟重试，回传 `data` 自动增量合并入 `orders.params` 且限 `<= 16KB`）；新增 `temp_orders` 公共清理任务。
  4. OpenAPI 契约与双端客户端同步（`server/third_party/openapi/openapi.yaml`、`frontend/apps/{admin,web}/packages/api-client/`）：全量补齐管理端与用户端新增接口契约并重新生成双端 TypeScript API Client。
- API/数据/权限/消息影响：新增 22 个 Admin 商业化路由与 11 个 API 商业化路由；产品子库新增 10 张表并扩展 `plans.allow_custom_price`（需执行 `cmd/migrate --scope=products`）；主库新增 11 个权限码（需执行 `cmd/seed`）；复用既有 `product` 队列与延迟交换机新增 3 类事件与 `temp_orders` Housekeeping 任务。
- 验证：新增 `server/tests/unit/commerce_model_test.go`，执行 `atlas migrate validate`、全套后端静态/边界/注释/代码规模/契约/Wire 门禁、`-race` 单测及双端前端契约/Lint/类型/构建全量门禁。
- 流程日志与性能影响：支付/退款 HTTP 入口仅执行极速短事务并投递 RabbitMQ（失败自动落主库 Outbox），会员权益发放/回收、渠道转化统计与外部 HTTP 回调全部异步解耦；用户会员查询经 Redis 缓存加速且跨版本自然到期自动惰性降级；订单列表纯单表 0 JOIN，归因冷数据与原始报文隔离至 `order_extras`。
- 风险和回滚：未执行真实外部数据库/RabbitMQ 进程联调（已通过全部静态门禁、`-race` 单测与契约构建校验）；上线前需按序执行 `cmd/migrate --scope=products` 与 `cmd/seed`。如需回滚可下线新路由并保留已迁移数据表，严禁物理删表。

## [2026-12-25] 产品套餐中心 — 新增多类型套餐表、后台双菜单软删除管理与客户端脱敏查询接口

- 需求/业务域编号：PRODUCT-PLAN-001（完整规格落盘于 `docs/features/product-plans.md`）。
- 变更范围：
  1. 共享模型与产品子库多类型套餐表（`server/model/{plan,product}.go`、`server/data/product/{ent/schema/plan.go,plan.go,data.go,errors.go}`、`server/migrations/product/20261225000002_add_plans.sql`、`server/pkg/redisx/keys/plan.go`）：在产品子库新增 `plans` 表，支持会员套餐（`plan_type=1`）与积分套餐（`plan_type=2`）单表多态与软删除（`deleted_at`）；售价与划线价采用整数分（`price_cents`/`original_price_cents`）；对 `code` 与 `payment_config->>'ios_product_id'` 建立未软删部分唯一二级索引，对 `wechat_mch_id` 与 `alipay_mch_id` 建立未软删部分二级索引；`ProductSchemaVersion` 升级至 `"20261225000002"`。
  2. 管理端与客户端分层服务（`server/services/admin/{model/{plan,permissions}.go,internal/{repository,biz}/plan.go,api/v1/{plan,api,ports}.go,api/router.go,cmd/server/wire.go}`、`server/services/api/{model/plan.go,internal/{repository,biz}/plan.go,api/v1/{plan,api}.go,api/router.go,cmd/server/wire.go}`）：Admin 新增 8 个按类型细分的套餐权限码与 `/admin/v1/membership-plans`、`/admin/v1/points-plans` 独立软删除 CRUD 接口（写后主动失效 Redis 缓存，跨类型 ID 操作返回 `404 PLAN_NOT_FOUND`）；API 新增免强制登录的 `GET /api/v1/plans?type=1|2` 与 `GET /api/v1/plans/:id`，脱敏隐藏后端收单商户号与后台备注，并通过 `pkg/redisx` 防穿透缓存加速且异常自动回源产品子库。
  3. 契约、双端 SDK 与管理后台双菜单（`server/third_party/openapi/openapi.yaml`、`frontend/apps/{admin,web}/packages/api-client/`、`frontend/apps/admin/src/{modules/plan/,navigation/,shared/status.ts}`）：同步双端 OpenAPI 客户端并封装 `plan` SDK 模块；管理后台新增 `'套餐'` 侧栏分组，下设「会员套餐」（`/plans/membership`）与「积分套餐」（`/plans/points`）独立菜单页，支持按元/分无损换算编辑、二级索引通道筛选、快捷启停与软删除。
- API/数据/权限/消息影响：新增管理端 `/admin/v1/{membership-plans,points-plans}` 及客户端 `/api/v1/plans`、`/api/v1/plans/:id`；产品子库新增 `plans` 表（需执行 `task migration:run -- --scope=products`）；主库新增 8 个 `product.plan.*` 权限码（需执行 `task seed:run`）；无新增 MQ 队列。
- 验证：新增 `server/tests/unit/plan_test.go`，执行 `task atlas:validate`、后端静态门禁与 `-race` 单测、以及双前端格式/Lint/类型/契约/单测/构建全量门禁 `task validate`。
- 流程日志与性能影响：C 端高频套餐查询命中 `product:{pid}:plans:{list,detail}` Redis 缓存（TTL 5m，防穿透空值 30s），写操作精准失效，避免产品子库读压力；后台关键写操作接入标准审计日志。
- 风险和回滚：未执行本地真实数据库 E2E 联调（仅完成全量静态门禁、单测与双端构建）；上线前需按序执行 `task migration:run -- --scope=products` 与 `task seed:run`。如需回滚可下线新接口并保留 `plans` 表，严禁物理删表。

## [2026-12-25] 数据架构 — 全面切换 Atlas 版本化 SQL 迁移与日志表按月分区自动维护

- 需求/业务域编号：DB-MIGRATION-ATLAS-001。
- 变更范围：
  1. Atlas 版本化迁移体系与双库基线（`server/atlas.hcl`、`server/migrations/{embed.go,master/20261225000001_init.sql,product/20261225000001_init.sql,*/atlas.sum}`、`server/pkg/atlasmigrate/runner.go`、`server/model/product.go`）：引入官方 `ariga.io/atlas-go-sdk/atlasexec`，通过内嵌 `embed.FS` 释放至临时目录并调用系统 `atlas CLI` 执行 `atlas migrate apply`；彻底移除主库与产品子库的 Ent `Schema.Create` 及历史 `premigrate.go`，Ent 仅保留为业务 CRUD 查询层，`ProductSchemaVersion` 升级对齐为 `"20261225000001"`。
  2. 两张日志大表按月声明式分区（`server/migrations/product/20261225000001_init.sql`、`server/data/product/{partitions.go,provisioner.go}`）：产品子库 `source_event_logs` 与 `user_operation_logs` 均定义为 PostgreSQL 声明式按月范围分区表（`PARTITION BY RANGE (created_at)`，复合主键 `(id, created_at)`，自带 `_default` 兜底分区）；`Provisioner` 在新库迁移后自动幂等创建当月及未来 3 个月子分区。
  3. Worker 定时分区预建与过期整月分区释放（`server/conf/config.go`、`server/deploy/configs/config.example.yaml`、`server/services/worker/internal/worker/{purge_partitions.go,purge_tasks.go,application.go}`）：新增 `worker.housekeeping.tasks.log_partitions`（默认开启、`ahead_months: 3`）定时为全部就绪产品子库预建未来月份分区；`source_analytics` 清理任务优先对 `source_event_logs` 超保留期的整月分区执行 `DETACH PARTITION CONCURRENTLY + DROP TABLE` 秒级释放磁盘并辅以分批兜底删除；`user_operation_logs` 含注销备份审计证据默认永久保留不自动删除。
  4. 任务入口与文档同步（`Taskfile.yml`、`docs/features/README.md`、`docs/00_project_map.md`）：新增 `task atlas:hash`、`task atlas:validate` 与 `task worker:partitions`。
- API/数据/权限/消息影响：无外部 HTTP 接口与消息契约变化；主库与产品子库 DDL 迁移完全收口至 Atlas（记录于 `atlas_schema_revisions` 表）；`source_event_logs` 与 `user_operation_logs` 改为按月分区表（项目未上线，新建库或重建测试库生效）。
- 验证：新增 `server/tests/unit/atlas_and_partitions_test.go`，执行 `task atlas:validate`、后端静态门禁、`-race` 单测与全量校验。
- 流程日志与性能影响：Worker 新增 `log_partitions.ensure.product_finished` 与 `source_analytics.purge.product_finished`（含 `dropped_partitions`）结构化日志；过期日志清理从循环 `DELETE` 升级为 `DROP TABLE` 整月秒级释放，消除表膨胀与 VACUUM 压力。
- 风险和回滚：所有执行 `cmd/migrate`、`cmd/seed` 与 `worker` 的开发机、CI 与生产主机必须安装 `atlas` CLI（可通过 `ATLAS_BIN` 指定路径）；后续所有表和字段变更须在 `server/migrations/{master,product}/` 新增版本 SQL 并运行 `task atlas:hash`。

## [2026-12-24] 用户认证、对象存储与 URL 变量化 — OAuth 绑定瘦身、纯对象 Key 头像接入多云阿里云 OSS 及 url_vars 动态域名替换

- 需求/业务域编号：STORAGE-OAUTH-URLVARS-001。
- 变更范围：
  1. OAuth 绑定表瘦身与个人信息收敛（`server/model/{product,user_rules}.go`、`server/data/product/{ent/schema/user_oauth_binding.go,user_oauth_binding.go,premigrate.go}`、`server/services/api/{model/oauth.go,internal/repository/oauth.go,internal/biz/{oauth,user_profile}.go}`、`server/services/admin/internal/biz/product_user.go`）：`user_oauth_bindings` 删除 `avatar` 列并保留 `nickname` 仅用于内部首次写入与静默刷新，`ProductSchemaVersion` 升级至 `"2026.12.v7"`；`UserOAuthBindingSummary` 及所有对外 API 彻底移除第三方昵称与头像字段，用户资料统一仅展示 `users` 表自身数据；第三方首次自动建号时 `users.avatar` 置空 `""`；全系统头像校验升级为 `ValidateAvatarKey`（仅允许纯相对对象 Key，禁止完整 URL 与路径穿越）。
  2. 一级云厂商配置与多云对象存储抽象（`server/conf/{cloud_storage_config,config}.go`、`server/deploy/configs/config.example.yaml`、`server/pkg/storage/`、`server/services/api/{model/storage.go,internal/biz/storage.go,api/v1/{storage,auth_config,api}.go,api/router.go,cmd/server/wire.go}`）：配置文件采用一级云厂商节点 `aliyun`（分离独立 `oss` 与 `cdn` 子块）及对称预留的 `volcengine`（字节跳动火山引擎 `tos` 与 `cdn`），配合厂商无关的 `storage` 策略段（`provider`/`cdn_provider`）；引入阿里云官方 Go SDK v2（`alibabacloud-oss-go-sdk-v2/oss`）封装统一 `storage.Storage` 接口、多云工厂与 `NoopStorage` 降级驱动；新增强鉴权接口 `POST /api/v1/storage/upload-sign` 签发限时 PUT 直传签名与规范对象 Key，并在 `GET /api/v1/auth/config` 透出公开 `cdnBaseUrl`。
  3. 授权回调 URL 域名变量化（`server/conf/url_vars.go`、`server/pkg/oauthx/types.go`、`server/services/admin/internal/biz/oauth_app.go`、`frontend/apps/admin/src/modules/oauth/OAuthAppsPage.vue`）：新增顶层 `url_vars` 字典配置与通用 `ResolveURLTemplate`/`ValidateURLTemplateSyntax`，OAuth 回调地址支持 `{变量名}` + `{product_key}` 组合替换（未配置变量时明确拦截），Admin 校验与表单提示同步更新。
  4. 契约、双端 SDK 与本地归档（`server/third_party/openapi/openapi.yaml`、`frontend/apps/{admin,web}/packages/api-client/`、`docs/features/user-auth-sms-captcha-oauth.md`、`docs/00_project_map.md`）：同步重生成双端 `generated.ts`，Web SDK 新增 `storage.createUploadSign` 并更新 `UserAuthConfig` 与 `UserOAuthBindingItem`。
- API/数据/权限/消息影响：新增 `POST /api/v1/storage/upload-sign`（需登录）；`GET /api/v1/auth/config` 新增 `cdnBaseUrl`；`GET /api/v1/users/me/oauth-bindings` 移除 `nickname`/`avatar`；产品子库 `user_oauth_bindings` 删除 `avatar` 列（`ProductSchemaVersion = "2026.12.v7"`）。
- 验证：新增 `server/tests/unit/storage_and_url_vars_test.go`，执行产品库迁移与全量前后端静态门禁、`-race` 单测及生产构建。
- 流程日志与性能影响：客户端直传 OSS 经预签名 PUT 直连源站，服务端零文件流带宽开销；头像与静态资源读取经独立 CDN 域名分发。
- 风险和回滚：`users.avatar` 仅接受纯对象 Key，若存量数据含外部 URL 可按需清洗或置空；`storage.enabled: false` 时服务安全降级不阻塞启动。

## [2026-12-24] 邮箱验证码登录与邮箱绑定 — 独立 email 队列幂等发送、自动注册直登与个人中心绑定/换绑

- 需求/业务域编号：EMAIL-AUTH-001。
- 变更范围：
  1. 共享模型、配置与邮件通道抽象（`server/model/{email,user_rules}.go`、`server/conf/{email_config,config}.go`、`server/deploy/configs/config.example.yaml`、`server/pkg/email/`）：新增邮件场景枚举（`login`、`bind`）与必填邮箱小写归一化校验 `ValidateEmail`；新增 `email` 全局配置段（默认 `provider: log`、6 位验证码、10 分钟有效期、60 秒冷却、5 次防爆破、单日 20 封上限与日志输出开关）及 `rabbitmq.queues.email` 独立队列配置；新增 `pkg/email.Sender` 通道抽象与默认 `LogSender`（日志 `email.code.dispatched` 输出验证码）。
  2. Redis 原子存储、独立 `email` 队列拓扑与 Worker 消费（`server/pkg/redisx/{keys/email.go,email_store.go,provider.go}`、`server/pkg/messaging/{routing,topology,event}.go`、`server/pkg/observability/metrics.go`、`server/services/worker/{consumer/handlers/email_send.go,internal/worker/{application,queue_target}.go,cmd/worker/wire.go}`）：`EmailStore` 复用包内兼容 Redis 5.x+ 的 Lua 原子脚本；RabbitMQ 新增独立队列 `{prefix}.email.worker`（绑定 `email.#`，专属 `.retry`/`.dead`）与事件 `email.message.send_requested`；Worker 注册 `EmailSendHandler` 支持 `-queue=email` 独立消费或 `-queue=all` 合并托管。
  3. 用户端邮箱发送、自动注册登录与绑定/换绑（`server/data/product/user.go`、`server/services/api/{model/email.go,internal/repository/{user,oauth}.go,internal/biz/{email,user_email_auth,user,provider}.go,api/v1/{email,user,api}.go,api/router.go,cmd/server/wire.go}`）：新增 `POST /api/v1/email/send`（前置消费滑动拼图票据 `captchaTicket`，`sysKey` 自动豁免，`bind` 场景校验登录态及未被他号占用）、`POST /api/v1/users/login/email`（未注册邮箱在分布式锁双检与唯一冲突自愈下自动创建 `register_way=5` 账号并签发双 Token）、`POST /api/v1/users/me/email/bind`（强鉴权，支持首次绑定与直接覆盖换绑并同事务记 `UserOpBindEmail=5` 操作审计日志）；同步在 OAuth 解绑防死号校验中计入 `hasEmail`。
  4. 契约、前端 SDK 与本地需求归档（`server/third_party/openapi/openapi.yaml`、`frontend/apps/{admin,web}/packages/api-client/`、`docs/features/user-auth-sms-captcha-oauth.md`、`docs/00_project_map.md`）：同步双端 OpenAPI 客户端，Web SDK 新增 `auth.sendEmailCode`、`auth.loginByEmail` 与 `user.bindEmail`。
- API/数据/权限/消息影响：新增 `POST /api/v1/email/send`、`POST /api/v1/users/login/email`、`POST /api/v1/users/me/email/bind`；新增独立队列 `{prefix}.email.worker`；直接复用产品库 `users.email` 既有唯一索引与 `register_way=5`，零数据库 DDL 迁移。
- 验证：新增 `server/tests/unit/email_auth_test.go`，并通过全量后端静态门禁、`-race` 单测与双前端门禁、单测及生产构建校验。
- 流程日志与性能影响：Worker 消费输出 `email.code.dispatched` 与 `email.message.processed` 结构化日志，登录自动建号输出 `email.login.user_auto_created`，绑定输出 `user.email.bound`；Redis 校验仅 1 次 Lua 原子往返。
- 风险和回滚：生产环境接真实 SMTP/云邮件网关前需将 `email.log_code_enabled` 设为 `false` 并切换 `email.provider`；零表结构变更，可随时直接回滚代码。

## [2026-12-24] 第三方多平台登录 — 微信全生态（PC扫码/公众号H5/微信小程序）+ QQ + 抖音 + 快手统一接入与全终端一步到位模型

- 需求/业务域编号：OAUTH-MULTI-PLATFORM-001。
- 变更范围：
  1. 共享枚举、配置与双库数据模型（`server/model/{oauth,user,user_log,product}.go`、`server/conf/{oauth_config,config}.go`、`server/deploy/configs/config.example.yaml`、`server/data/default/`、`server/data/product/`）：定义 4 平台（微信/QQ/抖音/快手）与 5 种终端形态（`1=web`, `2=mp`, `3=native`, `4=miniapp`, `5=minigame`）；主库新增 `oauth_subjects`（开放平台主体，全平台可选）、`oauth_apps`（核心骨架列 + `config jsonb` AES-256-GCM 密文存储凭证）、`product_oauth_apps`（`UNIQUE(product_id, oauth_app_id)` + `is_default` 支持单产品挂多端与矩阵多小程序）；产品子库升级至 `ProductSchemaVersion = "2026.12.v6"`，新增 `user_oauth_bindings`（同主体 `UnionID` 自动互通且各端独立保留 `open_id`，首次静默登录无 `UnionID` 时后续自动回填），`premigrate.go` 无损迁移存量 `users.unionid`/`qq_id` 后清理旧列，注销事务同步备份并清理绑定行。
  2. 统一多平台 SDK 引擎与 Redis 状态存储（`server/pkg/oauthx/`、`server/pkg/redisx/{keys/oauth.go,oauth_store.go,provider.go}`）：基于 `github.com/silenceper/wechat/v2` 实现微信 PC 扫码（`qrconnect`）、微信公众号内 H5 网页授权（支持 `snsapi_userinfo` 与 `snsapi_base` 静默跳过 `GetUserInfo`）及微信小程序（`Code2SessionContext`）；基于 `golang.org/x/oauth2` 实现 QQ（内置 `100048` 自动无感降级）与快手（`ua=pc`）；基于字节官方 `github.com/bytedance/douyin-openapi-sdk-go` 实现抖音 PC 扫码；基于兼容 Redis 5.x+ 的 Lua `GET+DEL` 脚本实现一次性 `state` 消费及后端密文缓存小程序 `session_key`。
  3. 管理端主体/应用账号池与产品级选用（`server/services/admin/{model/{permissions,oauth}.go,internal/repository/oauth_app.go,internal/biz/oauth_app.go,api/v1/oauth_app.go,api/router.go,cmd/server/wire.go}`、`frontend/apps/admin/`）：新增权限码 `system.oauth-app.{read,create,update,delete}`，提供主体 CRUD、应用账号池 CRUD（密钥留空不改、掩码展示）与产品第三方登录选用配置（保存时自动校验同平台主体一致性与每槽位默认主应用唯一性，并主动失效 Redis 缓存）；管理后台新增「第三方账号池」（`/oauth-apps`）与「第三方登录」（`/product-oauth-settings`）页面。
  4. 用户端公开登录与个人中心绑定解绑（`server/services/api/{model/{oauth,product}.go,internal/repository/oauth.go,internal/biz/{oauth,auth_config,user_session}.go,api/v1/{oauth,auth_config,api}.go,api/router.go,cmd/server/wire.go}`、`frontend/apps/web/packages/api-client/`）：扩展 `GET /api/v1/auth/config` 返回已启用的 `webOAuthProviders` / `mpOAuthProviders` / `miniAppOAuthProviders`；新增公开登录接口 `/api/v1/auth/oauth/{authorize,callback,miniapp/login}` 与强鉴权个人中心接口 `/api/v1/users/me/oauth-bindings{,/authorize,/callback,/miniapp,/unbind}`（内置绑定冲突拦截 `OAUTH_ACCOUNT_ALREADY_BOUND` / `OAUTH_PROVIDER_ALREADY_BOUND` 与解绑防死号保护 `CANNOT_UNBIND_LAST_AUTH`）；同步更新唯一契约 `openapi.yaml` 与双端私有 `@project/api-client`。
- API/数据/权限/消息影响：新增 11 个 Admin 接口与 8 个 User API 接口；主库新增 3 张表，产品子库新增 `user_oauth_bindings` 并清理 `users.unionid`/`qq_id`（`ProductSchemaVersion = 2026.12.v6`）；新增 4 个 `system.oauth-app.*` 权限码；无新增消息队列。
- 验证：新增 `server/tests/unit/oauth_test.go`，执行主库与产品库迁移，并通过全量后端静态门禁、`-race` 单测及 Admin/Web 双前端门禁、测试与生产构建校验；完成二轮代码审查加固（消除 PostgreSQL 事务内重试 `25P02` 风险与并发首登竞态、全局应用改密/停用级联清理产品缓存、落实微信/抖音 SDK 硬超时与 503/401 错误细分、回调 `state` 强绑 `DeviceCode`、移除隐式 `*ent.*` 跨层传递、消除管理端 N+1 聚合计数并补齐结构化流程日志），同时沉淀 `docs/AI_PITFALLS.md` 接入 `AGENTS.md`。
- 流程日志与性能影响：产品第三方应用配置经 Redis 5 分钟缓存（故障降级回源），回调 `state` 仅 1 次 Redis Lua 原子往返；微信小程序 `session_key` 严格隔离在后端加密缓存不下发前端。
- 风险和回滚：生产环境建议在 `config.yaml` 中独立配置 `oauth.secret_key`（>= 32 字节）；若需回滚可先恢复代码，产品库旧列数据已无损迁移至 `user_oauth_bindings`。

## [2026-12-23] 滑动拼图人机验证 — 发短信前置滑动拼图一次性票据防护

- 需求/业务域编号：CAPTCHA-SLIDE-001。
- 变更范围：
  1. 后端滑动拼图引擎与配置（`server/conf/captcha_config.go`、`server/conf/config.go`、`server/deploy/configs/config.example.yaml`、`server/pkg/captcha/`、`server/pkg/observability/metrics.go`）：引入开源 `github.com/wenlng/go-captcha/v2/slide` 与 `go-captcha-assets` 素材库，封装线程安全 `SlideGenerator`；新增全局 `captcha` 配置（`enabled: true`、`challenge_ttl: 2m`、`ticket_ttl: 2m`、`tolerance_px: 5`）及拼图生成/核验原子指标。
  2. Redis 一次性挑战与票据存储（`server/pkg/redisx/{keys/captcha.go,captcha_store.go,provider.go}`）：基于全版本兼容 Lua `GET+DEL` 原子脚本实现挑战坐标与 `captchaTicket` 一次性消费，严格绑定 `productId + deviceCode` 防止跨设备/跨产品重放。
  3. 用户端拼图接口与发短信前置拦截（`server/services/api/{model/captcha.go,internal/biz/captcha.go,internal/biz/sms.go,api/v1/captcha.go,api/v1/sms.go,api/router.go,cmd/server/wire.go}`）：新增 `POST /api/v1/captcha/slide` 与 `POST /api/v1/captcha/slide/verify`；`POST /api/v1/sms/send` 新增 `captchaTicket` 强制前置核验（缺失返回 `400 CAPTCHA_REQUIRED`，无效或过期返回 `401 CAPTCHA_INVALID`；合法 `sysKey` 内部子系统调用自动豁免）。
  4. 契约与前端集成（`server/third_party/openapi/openapi.yaml`、`frontend/apps/admin/packages/api-client/`、`frontend/apps/web/packages/api-client/src/modules/captcha.ts`、`frontend/apps/web/src/shared/captcha/SlideCaptchaModal.vue`、`frontend/apps/web/src/modules/home/`、`docs/00_project_map.md`）：同步双端 OpenAPI 客户端，Web SDK 新增 `captcha` 模块（`createSlide`/`verifySlide`），Web 联调工作台集成开源 `go-captcha-vue` v2 滑动拼图弹窗实现“滑块核验 → 签发票据 → 自动发短信”闭环。
- API/数据/权限/消息影响：新增 `POST /api/v1/captcha/slide`、`POST /api/v1/captcha/slide/verify`，`POST /api/v1/sms/send` 新增 `captchaTicket` 请求字段；无数据库表结构、权限码或消息队列变更。
- 验证：新增 `server/tests/unit/captcha_test.go`，通过全量后端与双端前端门禁、`-race` 测试及生产构建校验。
- 流程日志与性能影响：拼图底图与滑块图实时内存切图耗时约数毫秒级，坐标与票据核验各仅 1 次 Redis Lua 原子往返。
- 风险和回滚：可通过配置 `captcha.enabled: false` 一键关闭前置拦截，或回滚代码恢复。

## [2026-12-23] 短信验证码与手机号登录 — 统一幂等 SMS 队列发送与手机号验证码登录

- 需求/业务域编号：SMS-PHONE-LOGIN-001。
- 变更范围：
  1. 共享模型与配置（`server/model/sms.go`、`server/model/user_rules.go`、`server/conf/sms_config.go`、`server/conf/config.go`、`server/deploy/configs/config.example.yaml`）：新增短信场景枚举（`login`、`bind`）与必填手机号/验证码/幂等键校验；新增全局 `sms` 配置段（默认 `provider: log`、6 位验证码、5 分钟有效期、60 秒冷却、5 次防爆破上限、单日 20 条上限与验证码日志输出开关）及 `rabbitmq.queues.sms` 独立队列配置。
  2. 短信网关抽象、Redis 原子存储与独立 `sms` 队列拓扑（`server/pkg/sms/`、`server/pkg/redisx/{keys/sms.go,sms_store.go,provider.go}`、`server/pkg/messaging/{routing,topology,event}.go`、`server/pkg/observability/metrics.go`）：新增 `pkg/sms.Sender` 统一网关下发接口与默认 `LogSender`（结构化日志输出明文验证码，预留对接云厂商短信 API）；基于 Redis Lua 原子脚本实现 `PrepareSend`（请求幂等键复用、60s 冷却锁、自然日频控）、`RollbackSend`（MQ+Outbox 双故障回滚）与 `VerifyAndConsume`（匹配即销毁、错误达上限即销毁）；RabbitMQ 新增物理独立的 `{prefix}.sms.worker`（绑定 `sms.#`）及专属 `.retry`/`.dead` 队列。
  3. 用户端统一发送与手机号登录（`server/data/product/user.go`、`server/services/api/{model/sms.go,internal/repository/user.go,internal/biz/{sms,user_phone_login,user_session,user_profile}.go,api/v1/{sms,user,api}.go,api/router.go,cmd/server/wire.go}`）：新增统一幂等短信发送用例 `SmsUsecase.Send` 与 `POST /api/v1/sms/send`（`bind` 场景校验登录态及手机号未占用），以及 `POST /api/v1/users/login/phone`（未注册手机号在分布式锁双检与唯一冲突自愈下自动创建 `register_way=3` 账号并发布 `product.user.registered`，复用统一双 Token 会话签发）；为免密注册账号的改密/密码注销补充 `PASSWORD_NOT_SET` 保护。
  4. Worker 独立 `sms` 队列消费（`server/services/worker/{consumer/processor.go,consumer/handlers/sms_send.go,internal/worker/{application,queue_target}.go,cmd/worker/{main,wire}.go}`、`Taskfile.yml`）：修复非 `product.*` 事件统一走主库 `processed_messages` 幂等分流；注册 `SmsSendHandler` 复用公共消费引擎，支持 `task worker:run -- -queue=sms` 独立运行、逗号多队列组合及 `-queue=all` 统一托管。
  5. 契约与前端同步（`server/third_party/openapi/openapi.yaml`、`frontend/apps/admin/packages/api-client/`、`frontend/apps/web/packages/api-client/`、`frontend/apps/web/src/modules/home/`、`docs/00_project_map.md`）：同步 OpenAPI 契约与双端生成客户端；Web SDK `auth` 模块新增 `sendSmsCode` 与 `loginByPhone`（自动落盘双 Token），联调工作台新增短信发送与手机号验证码登录调试区。
- API/数据/权限/消息影响：新增 `POST /api/v1/sms/send` 与 `POST /api/v1/users/login/phone`；新增 RabbitMQ 独立队列 `{prefix}.sms.worker`（含 `.retry`/`.dead`）与事件 `sms.message.send_requested`；复用产品子库 `users.phone` 既有唯一索引与 `register_way=3`，无需数据库迁移或新增权限码。
- 验证：新增 `server/tests/unit/sms_auth_test.go`，并通过 `task validate` 全量门禁（格式、静态分析、导入边界、中文注释、代码规模、OpenAPI 契约、Wire 校验、前后端测试与构建）。
- 流程日志与性能影响：Worker 消费时输出 `sms.code.dispatched`（含验证码便于开发联调拿取）与 `sms.message.processed` 结构化日志，并新增 `sms_*` 原子指标；发送与核验各仅执行 1 次 Redis Lua 原子往返，不阻塞 HTTP 线程等待外部短信网关。
- 风险和回滚：生产环境上线真实短信通道前需将 `sms.log_code_enabled` 置为 `false` 并切换 `sms.provider`；回滚代码即可恢复，无数据库结构变更。

## [2026-12-23] 内部鉴权（sysKey 改进版）与客户端传输层混合加密 + 管理后台加解密调试工具

- 需求/业务域编号：INTERNAL-AUTH-CRYPTO-001。
- 变更范围：
  1. `sysKey` 内部鉴权（`server/conf/security_config.go`、`server/pkg/internalauth/`、`server/services/common/{user_auth,internal_auth}.go`、`server/cmd/syskey/`）：支持内部子系统携带 `Authorization: sysKey <HS256 JWT>` 免用户登录调用用户端 `/api/v1/*` 接口；按子系统独立密钥（支持多密钥轮换）、启停状态、IP/CIDR 白名单、产品授权范围、代码内置 + 配置追加禁止路由黑名单（`internal_auth.denied_routes`）与目标用户启用态校验；跳过在线会话与 3 台设备上限；`user_operation_logs` 新增 `UserOperatorTypeInternal = 3` 并在 `params.client_id` 记入调用方标识。
  2. 客户端请求与响应 `data` 混合加密（`server/pkg/cryptox/`、`server/services/common/crypto_middleware.go`、`server/cmd/cryptokey/`、`server/services/api/api/v1/crypto.go`）：基于 `RSA-OAEP-2048 (SHA-256) + AES-256-GCM` 与 `config.yaml` 全局模式开关（`off | optional | required`）+ 单私钥文件；中间件严格置于 `OptionalUserAuth` 之后以防伪造 `sysKey` 头绕过强制加密；响应仅加密 `data` 字段（外层 `code`/`message`/`requestId` 保持明文）；新增公开公钥接口 `GET /api/v1/crypto/public-key`；自动跳过聚合查询子请求及默认免加密的合法 `sysKey` 调用。
  3. 管理后台加解密调试接口与页面（`server/services/admin/{model/permissions.go,api/v1/crypto.go,api/router.go}`、`frontend/apps/admin/`）：新增权限码 `system.crypto.debug` 与受审计保护的 `POST /admin/v1/crypto/encrypt`、`POST /admin/v1/crypto/decrypt`（支持请求信封解密及凭请求 `key`/临时 `aesKey` 解密响应 `data`）；Admin SDK 新增 `modules/crypto.ts`，管理后台 `系统` 菜单新增「加解密调试」（`/crypto-debug`）页面。
  4. Web SDK 自动透明加解密（`frontend/apps/web/packages/api-client/`）：`PlatformAdapter` 新增可选 `CryptoAdapter`（`webcrypto.ts` 基于标准 WebCrypto 实现，保持核心层零 DOM 依赖），`transport.ts` 单飞拉取 `/api/v1/crypto/public-key` 按服务端模式自动加密请求、解密响应 `data`（遇到 `400 DECRYPT_FAILED` 时自动清缓存重拉公钥重试 1 次），业务代码零改动。
  5. 整站审查加固（`server/services/common/{middleware,user_auth}.go`、`server/pkg/app/http.go`、`server/services/api/api/v1/batch.go`、`server/services/admin/internal/repository/product_user.go`、`frontend/apps/admin/vite.config.ts`）：CORS 放行 `X-Encrypt`/`X-Encrypt-Key` 并暴露 `X-Encrypted`；Panic 恢复升级为标准 `500 INTERNAL_ERROR` JSON 信封；HTTP Server 补齐读写与空闲超时；用户端聚合查询子请求复用外层已验 `UserPrincipal`；操作日志正确展示 `内部系统(<client_id>)`；Admin 前端拆出 `vendor-element-plus` 与 `vendor-vue` 消除单块 >500 kB 告警。
- API/数据/权限/消息影响：新增 `GET /api/v1/crypto/public-key`、`POST /admin/v1/crypto/encrypt`、`POST /admin/v1/crypto/decrypt` 并同步 `openapi.yaml` 与双端生成产物；主库权限目录新增 `system.crypto.debug`（需执行 `task seed:run`）；无数据库表结构或消息队列变更。
- 验证：新增 `internal_auth_test.go`、`crypto_test.go` 与 Web SDK 真实 WebCrypto 往返单测，通过全量后端/前端门禁、生产构建及本地三服务 E2E 联调。
- 流程日志与性能影响：新增 `internal.call` 结构化审计日志；`crypto.mode=off` 时零加密开销，开启时单次 RSA-2048 私钥解包约 1ms 级。
- 风险和回滚：`internal_auth.enabled` 默认 `false`、`crypto.mode` 默认 `off`，完全向后兼容；可随时通过配置回退关闭。

## [2026-12-22] 用户鉴权与双端 SDK 深度加固 — 故障降级 503、缓存回填兜底、三态解绑与跨端 HttpClient

- 需求/业务域编号：REVIEW-FIX-001。
- 变更范围：
  1. 鉴权中间件与在线态加载器加固（`server/services/common/user_auth.go`、`server/services/api/internal/repository/user_session.go`）：`UserAuthStateLoader` 新增 `ReloadAuthState` 直查产品子库并覆盖回写 Redis；当 Redis/产品库异常时返回 `503 AUTH_STATE_UNAVAILABLE`（严禁伪装成 `401 TOKEN_REVOKED` 踢出用户）；当缓存缺失会话或缓存 `gen` 落后于 Token `gen`（并发回填竞态）时自动直查库复核放行。
  2. 管理端可空字段三态解析与配置缓存延迟双删（`server/services/admin/api/v1/product_user.go`、`server/services/admin/internal/biz/product_setting.go`）：为 `phone`/`email`/`remark` 引入 `optionalString` 三态反序列化，显式传 `null` 触发解绑/清空、省略则保持原值；更新认证开关后增加 500ms 非阻塞延迟双删。
  3. 宽限期刷新轮换与自助注销路由调整（`server/data/product/user_session_tx.go`、`server/services/api/api/router.go`、`server/third_party/openapi/openapi.yaml`、`frontend/apps/web/packages/api-client/src/modules/user.ts`）：宽限期重试同步保留原最新刷新哈希（`SetPrevRefreshHash(sess.RefreshHash)`）避免多端实例误判重放；用户自助注销由带 Body 的 `DELETE /api/v1/users/me` 迁移至 `POST /api/v1/users/me/cancel` 以兼容全端网关与代理。
  4. 可移植 Web SDK 跨端与并发刷新加固（`frontend/apps/web/packages/api-client/src/`、`scripts/check-sdk.mjs`）：`PlatformAdapter` 以平台无关 `HttpClient` 替代 `typeof fetch`，移除核心层对 `Response`/`DOMException` 的依赖并收紧 `check-sdk.mjs` 门禁；`performRefresh` 按 `productKey` 隔离单飞 Map 并在加锁后 `hydrate` 重读底层存储；`TOKEN_EXPIRED` 且无 `refreshToken` 时自动清理本地会话并回调 `onSessionInvalid('expired', ...)`；暴露 `sdk.ready` 初始水合 Promise，并同步 `AUTH_STATE_UNAVAILABLE` 错误码（不清理本地会话）。
- API/数据/权限/消息影响：客户端自助注销路径调整为 `POST /api/v1/users/me/cancel`，同步更新 OpenAPI 契约与双端生成客户端；无数据库表结构、权限码或消息队列变更。
- 验证：补充 `user_lifecycle_test.go`（503 故障降级、缓存落后直查库、管理端 `null` 解绑三态）与 `api-client.spec.ts`（多产品并发刷新隔离、无刷新凭证清理、503 不清会话、`sdk.ready` 与纯 `HttpClient` 模拟），通过全量后端/前端门禁与本地 E2E 回归。
- 流程日志与性能影响：正常鉴权命中缓存路径无额外查询；仅在缓存落后或会话缺失的极低频竞态路径回源复核一次 DB 并回写缓存。
- 风险和回滚：如外部旧调用方直接请求 `DELETE /api/v1/users/me`，需切换至 `POST /api/v1/users/me/cancel`。

## [2026-12-22] 双端 SDK 可移植架构升级与后端单文件职责整理

- 需求/业务域编号：ARCH-SDK-001。
- 变更范围：
  1. 可移植 Web 客户端 SDK 重构（`frontend/apps/web/packages/api-client/`）：引入 `platform/{types,browser,memory}.ts` 隔离浏览器/uni-app/Node 运行时（`localStorage`/`navigator` 仅允许出现在 `platform/browser.ts`）；新增 `session/{token-store,session-manager}.ts` 将按产品隔离的双 Token 存储、提前 5 分钟主动刷新、`401 TOKEN_EXPIRED` 单飞重放、跨标签页同步与设备码管理全部收口进 SDK；按业务域拆分 `modules/{auth,user,event,system}.ts` 并统一直接返回 `data`（`requestId` 经 `onResponse` 钩子与 `ApiError` 暴露）；收口 `core/error-codes.ts` 与 `enums/index.ts`；新增 `sdk:build` 独立构建（输出 ESM + `.d.ts`）与 `scripts/check-sdk.mjs` 边界门禁。
  2. Web 应用瘦身迁移（`frontend/apps/web/src/`）：移除 `product-context.ts` 与 `app/api.ts` 中的本地 Token 与设备码存储逻辑，统一委托 `webSdk`；更新 `sandbox.ts`、`health.ts`、`HomePcView.vue` 及双端前端测试。
  3. Admin SDK 模块化与枚举收口（`frontend/apps/admin/packages/api-client/`）：将原 333 行平铺 `client.ts` 拆分为 `modules/{system,product,product-user,analytics,query}.ts` 与 `enums/index.ts`，`useProductUsersPage.ts` 复用 SDK 枚举格式化函数；新增 `scripts/validation/check-sdk.mjs` 守卫零框架依赖。
  4. 后端单文件职责拆分（纯结构调整，零接口行为变更）：将 `server/services/api/model/model.go` 拆分为 `error.go`、`product.go`、`user.go`、`session.go`、`event.go`；将 `services/api/internal/biz/user.go` 拆出 `user_profile.go`；将 `services/admin/api/v1/product_user.go` 拆出 `product_user_logs.go`。
- API/数据/权限/消息影响：零后端 API、数据库、权限码或消息队列变更。
- 验证：通过全量后端门禁与 `-race` 测试、`check-frontend-limits.mjs`、Web `sdk:build` 与双端 `check-sdk.mjs`、全量前端单测与生产构建。
- 流程日志与性能影响：无新增外部运行时依赖；Web SDK 内存镜像缓存双 Token 减少重复存储读取。
- 风险和回滚：纯前端 SDK 结构与后端同包文件拆分，无数据迁移风险。

## [2026-12-22] 产品用户体系升级 — 账号密码注册开关、后台管理/注销备份、多设备上限挤下线与双 Token 主动刷新

- 需求/业务域编号：USER-LIFECYCLE-001。
- 变更范围：
  1. 产品子库表结构一次性升级（`ProductSchemaVersion = "2026.12.v5"`，`server/data/product/ent/schema/`、`server/model/`）：扩展 `users` 表（新增 `email`、`avatar`、`unionid`、`qq_id`、`register_way`、`remark`、`last_login_at`、`params`、`cancelled_at`，状态新增 `2=已注销`）；新增产品级键值配置表 `settings`（默认幂等初始化 `auth` 注册/登录开关与 `max_devices=3`）、登录会话表 `user_sessions`（兼作登录记录、在线设备上限控制与双 Token 刷新轮换）与只追加操作/注销备份日志表 `user_operation_logs`。
  2. 多设备上限与双 Token 主动刷新（`server/pkg/auth/`、`server/services/common/user_auth.go`、`server/data/product/user_session*.go`、`server/services/api/`）：`UserClaims` 增加 `sid` 与 `gen`；登录单事务锁定用户行，替换同设备旧会话并按 `max_devices`（默认 3）挤掉最早会话；新增 `POST /api/v1/users/token/refresh` 主动刷新，Refresh Token 采用 `<sid>.<secret>` 格式并绑定设备码，刷新后旧代 Token 保留 10 分钟宽限期，超窗重放自动安全吊销会话；`OptionalUserAuth` / `RequireUserAuth` 经只读缓存加载器校验在线会话并精准返回 `TOKEN_EXPIRED`、`TOKEN_KICKED`、`TOKEN_REVOKED`。
  3. 注册开关、后台用户全生命周期管理与用户自助（`server/services/admin/`、`server/services/api/`、`server/services/worker/`）：新增产品子库认证设置读写（`GET/PATCH /admin/v1/product-settings/auth`、`GET /api/v1/auth/config`），关闭注册后 API 注册返回 `403 REGISTER_DISABLED`，后台创建不受影响；API 注册移除手机号参数，新增 `POST /api/v1/users/logout`、`PATCH /api/v1/users/me`、`POST /api/v1/users/me/password`（改密仅下线其他设备）与 `DELETE /api/v1/users/me`（自助注销）；后台新增创建用户、扩展编辑（手机/邮箱/头像/备注）、重置密码、注销（占位用户名 `~c<id>` + 清空唯一联系字段 + 完整快照写入 `user_operation_logs`）、操作日志游标分页与在线设备强制下线；Worker 新增 `user_sessions` 定时清理任务（默认保留 180 天，仅删已失效/过期会话）。
  4. OpenAPI 契约与双端前端（`server/third_party/openapi/openapi.yaml`、`frontend/apps/admin/`、`frontend/apps/web/`）：同步全部新增路由、权限码与 Schema 并重新生成双端 `@project/api-client`；Admin 产品用户页升级支持注册与设备上限设置、新建/编辑/重密/注销、设备会话与操作日志抽屉；Web 私有客户端新增双 Token 提前刷新与 `TOKEN_EXPIRED` 单飞重放拦截及跨标签页同步。
- API/数据/权限/消息影响：产品子库新增 3 张表并扩展 `users` 表（需执行 `task migration:run -- --scope=products`）；主库新增 7 个产品业务权限码（需执行 `task seed:run`）；API 端登录返回双 Token（保留 `token` 字段兼容），**旧单 Token 无 `sid` 需重新登录**。
- 验证：补充 `user_lifecycle_test.go` 与 `services/api/internal/biz/user_test.go`，通过全量 `task validate`。
- 流程日志与性能影响：每个携 Token 业务请求增加一次 Redis GET（命中不查库，异常降级回源局部索引）；登录与刷新在用户/会话行锁下短事务执行，bcrypt 校验位于事务外。
- 风险和回滚：上线后存量未含 `sid` 的旧客户端 Token 将被拒绝并引导重新登录，建议低峰期发布。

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
