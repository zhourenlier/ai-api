# OPS 工程开发规则与阶段门禁细则

本文件是仓库工程实施、架构分层、数据库迁移、异步消息与交付验证的**完整细则真源**（与 `AGENTS.md` 红线总纲、`docs/AI_PITFALLS.md` 踩坑库及 `docs/rules/payment-and-ledger.md` 专项规则配套使用）。

## 1. 阶段门禁

| 阶段 | 必需产物 | 通过标准 |
| --- | --- | --- |
| 需求确认 | 本地功能需求文档（`docs/features/<domain>.md` + 索引） | 目标、已确认业务决策、边界、角色权限、主库/产品子库归属、高增长表容量方案、失败补偿路径和验收标准持久化落盘 |
| 架构与接口 | ADR、OpenAPI、接口与业务域文档 | 路由授权信任分组、鉴权、错误码、状态码（含 `429` 限流）、分页（`<=100`）、分库边界、异步自愈三件套和依赖方向明确 |
| 实现 | 模块化分层代码、公共封装复用、中文备注、目录 README | 通过单向依赖、上下文常量化、公共封装、全量中文注释、代码规模与双库/Atlas 迁移边界校验 |
| 测试联调 | 单元/契约测试、真机 E2E 审计、流程日志、性能分析 | `task validate`（或 `node scripts/validate.mjs`）全绿；涉及迁移/资金/积分/MQ 的改动通过 `local-e2e-audit` 真机验证 |
| Review | `docs/CHANGELOG.md`、`docs/00_project_map.md`、风险与回滚 | 计划、实现、验证证据和纯代码/配置级无损回滚方案一致 |

## 2. 四服务架构、路由信任边界与公共封装细则

- **四常驻进程职责与单向依赖**：
  - `services/api`（默认 `:8000` 用户端业务 API）、`services/admin`（默认 `:8001` 管理后台 API）、`services/common`（默认 `:8002` 跨产品轻量收银台与第三方 Webhook/OAuth 回跳网关）均严格遵循 `cmd → internal/server → api/router → api/v1 → internal/biz → internal/repository → data/pkg` 单向依赖；
  - `server/model` 仅依赖 Go 标准库；`server/pkg`（含跨服务 HTTP 中间件库 `server/pkg/httpmw`）不得依赖业务服务、`data/*` 或 Ent；
  - `services/worker` 的消费/补发/清理引擎（`consumer`、`relay`、`purge`）禁止直接依赖 `data/*`、Ent 或 HTTP，持久化一律经 `internal/worker/adapter_*.go` 窄接口注入；
  - Repository 向 `biz` 返回的数据必须转换为领域结构体或只读 Record，严禁跨层返回 `*ent.*` 指针。
- **传输层与路由授权信任分组**（由 `check-contract.go` 与 `check-handler-conventions.go` 双重门禁校验）：
  - `internal/server` 只装配 Gin Engine 与进程生命周期（统一经 `pkg/app.RunWithSignal` 启动并保障 `defer cleanup()` 释放连接池）；`api/router*.go`（支持按域拆分为多个 `router*.go` 文件）只按信任边界分组并挂载中间件；`api/v1` 只做参数绑定、上下文读取与响应转换。
  - `services/api/api/router*.go` 固定拆分为四层：`registerSystemPublic*`（健康检查、加密公钥）→ `registerPublic*`（挂载 `InternalOnlyHandler` 零 IO 忽略残留 Bearer Token）→ `registerOptionalAuth*` → `registerRequiredAuth*`（组级统一将 `RequireUserAuth` 置于 `CryptoTransport` 之前拦截未授权大包体，严禁单条路由手挂 `requireAuth`；未登录登录与已登录绑定必须拆为独立路由）。
  - `services/admin/api/router*.go` 固定拆分为三层：`registerPublic*` → `registerPlatformAuth*`（主库域，不受单产品维护拦截）→ `registerProductScopedAuth*`（挂载 `ResolveProduct`）；所有管理端业务写路由（`POST`/`PATCH`/`DELETE`）必须统一使用 `middlewares.auditAuth(permission, action, targetType, handler)...` 单点绑定权限码与审计，高危动作（如积分核减、订单退款）独立设权限码。
  - `services/common/api/router*.go` 固定拆分为 `registerHealthRoutes`、`registerPublicPageRoutes`、`registerWebhookRoutes` 三类无会话外部边界。
- **强制复用的前后端公共封装清单**（严禁复制粘贴手写变体）：
  - **跨包标识常量化与时区统一**：`gin.Context` 读写严禁传字符串字面量，统一引用 `httpx.RequestIDKey`、`httpx.ResponseCodeKey`、`httpkit.AuditTargetIDKey`、`httpkit.PermissionContextKey` 等唯一常量；`context.WithValue` 统一使用包私有自定义 key 类型（禁止裸字符串）；生产代码严禁直接使用 `time.Local`，统一通过 `conf.Analytics.Location()` 获取业务时区（见 ADR 0004）；
  - **HTTP 绑定与校验**：路径 `:id` 统一用 `httpx.ParsePathID` / `httpx.RequirePositivePathID`；标准分页统一用 `httpx.ParsePage`（内置 `pageSize > 100` 截断为 `100`）与 `httpx.PageResponse[T]`；产品与登录主体提取统一用 `httpmw.RequireProductContext`、`httpmw.RequireUserPrincipal(WithMessage)`；管理端错误映射与审计目标写入统一用 `services/admin/api/v1/httpkit`；
  - **数据与 Worker 底座**：产品 `settings` JSONB 读写统一用泛型 `getJSONSetting[T]` / `saveJSONSetting`；各服务仓储打开产品库统一走包内唯一 `OpenProductDB`；Worker 跨产品巡检/清理统一走 `forEachReadyProductDB` 与 `runBatchLoop`；
  - **前端公共约定**：Admin 确认弹窗优先复用 `src/shared/useConfirmMutation.ts`（`runWithConfirm` / `runWithPrompt`），直调 `ElMessageBox` 必须同时静默忽略 `'cancel'` 与 `'close'`；产品作用域模块必须挂载 `ProductContextBanner` 并 `watch(currentProductKey)` 联动刷新；金额展示复用 `formatMoneyCents` / `centsToYuan`；Web PC 与 Mobile 页面必须共享同一 `useXxx.ts` 业务 Composable，防止单端漏接能力。
- **集中测试目录、全量中文文档注释与代码规模红线**：
  - **集中式 `tests/` 目录规范**（由 `check-provider-boundaries.mjs` 与 `check-import-boundaries.go` 共同守卫）：业务源码目录严禁散落 `*_test.go`，所有 Go 测试统一放入 `server/tests/` 或 `server/services/{admin,api,common,worker}/tests/`（便于按服务测试 `internal/` 包；集中测试包豁免生产依赖方向限制）。
  - **中文文档注释**：核心代码包与业务模块非空目录必须维护中文 `README.md`；工具/部署/迁移/测试子树（`.github`、`.githooks`、`scripts`、`templates`、`third_party`、`server/migrations`、`server/deploy`、`server/tests`、`server/services/*/tests`）及自解释目录名（`tests`、`assets`、`styles`、`icons`、`types`、`enums`、`generated`、`public`、`__snapshots__`）自动豁免缺失检查。每个手写 Go 包与前端核心 `.ts` 文件顶部提供中文模块说明；所有手写 Go 函数/方法及前端导出函数紧邻声明提供具体中文职责备注（严禁“处理逻辑”、“TODO”等套话）。
  - **Go 规模上限**（豁免 `ent/`、`wire_gen.go`、`tests/`、`*_test.go`）：单文件 ≤ 700 行（严格单文件单一独立业务）、单函数 ≤ 120 行（`services/{admin,api,common}/api/router*.go` 声明式路由注册文件豁免）、普通函数参数 ≤ 6 个（`New*`/`provide*` ≤ 12 个）、控制流嵌套 ≤ 4 层；单目录手写 `.go` ≤ 20 个精准强制校验 `pkg/**`、`data/{default,product}/<subpkg>`、`services/{admin,api,common}/{api/v1,internal/{biz,repository,server}}/<subpkg>` 与 `services/worker/{consumer,relay,purge}`（`model`/`conf`/`cmd`/`migrations`、顶层平铺目录、`services/worker/consumer/handlers` 与 `services/worker/internal/worker` 放开）。
  - **前端规模上限**（豁免 `generated/`、`*.d.ts`、`*.spec.ts`）：单 `.vue` ≤ 1000 行（`<script>` ≤ 350 行、`<style>` ≤ 250 行）、单 `.ts` ≤ 800 行（`packages/api-client/src/types.ts` 及 `packages/api-client/src/types/*.ts` 纯类型汇总文件豁免）、普通函数 ≤ 120 行（`use*`/`create*` ≤ 300 行）、参数 ≤ 5 个、嵌套 ≤ 4 层；禁建 `utils/helpers/misc` 杂物桶文件。

## 3. 双库架构、Atlas 版本化迁移与 Redis/MQ 基础设施

- **契约与状态码**：`server/third_party/openapi/openapi.yaml` 是唯一契约真源（仅用 `GET`/`POST`/`PATCH`/`DELETE`，支持通用语义化路径参数 `:param` 自动映射 `{param}`，其中主键 `:id` 仍统一走 `httpx.ParsePathID` / `RequirePositivePathID`；兼容 `/open/v1` 前缀路由及 `open`/`openV1` 路由组；无契约特例仅限 `common` 外部回调网关）；响应信封固定 `{ code, message, data, requestId }`，HTTP 状态码仅限 `200/201/202/400/401/403/404/409/429/500/503`（`429` 仅限 `RATE_LIMITED` / `QUOTA_EXCEEDED` 并按需带 `Retry-After`，见 ADR 0006；下游/缓存/鉴权存储不可用统一映射 `503` 而非 `500`）。
- **外部托管基础设施与应用镜像边界**（见 ADR 0008）：PostgreSQL（`pgx/v5/stdlib`）、Redis、RabbitMQ 均由外部环境提供；允许维护前后端无状态应用镜像构建与测试服打包脚本，但严禁编排数据库/Redis/MQ 容器、严禁服务启动时自动迁移、严禁将真实配置或密钥打入镜像。
- **Redis 缓存、锁与跨版本兼容**：
  - 全仓仅 `pkg/redisx` 可直接导入 `go-redis/v9`；所有 Key 经 `pkg/redisx/keys/` 统一构造；
  - 读多写少配置/列表优先使用 `redisx.GetOrLoad`（内置 singleflight 防击穿与故障降级回源），写后使用 `DeleteDetached` 主动失效；**修改或停用主库全局资源池（如 `oauth_apps`、`payment_accounts`）时，必须反查所有引用它的 `product_id` 并级联失效产品级缓存**；
  - Lua 脚本严禁使用 `KEEPTTL`、`GETDEL` 等 Redis 6+ 指令（统一用 `PTTL + SET ... PX`、`GET + DEL` 兼容 Redis 5.x）；一次性票据（滑块、OAuth `state`）必须同时绑定并核验 `productId + deviceCode`（已登录再绑 `userId`）。
- **双库隔离、Atlas 版本化迁移与分区治理**（见 ADR 0002、0005）：
  - 主库模型位于 `server/data/default/ent/schema/`，产品子库模型位于 `server/data/product/ent/schema/`；Ent 仅作类型安全 CRUD 查询层，**所有 DDL 完全收口至 `server/migrations/{master,product}/` 并由 `pkg/atlasmigrate` 调用 `atlas CLI` 受控执行**；
  - 新增或修改表/列/索引：同步更新 Ent Schema（重生成 `ent`）+ 新增版本化 `.sql` 迁移文件 +（产品库改动时）同步更新 `model.ProductSchemaVersion` + 执行 `task atlas:hash` 与 `task atlas:validate`；在存量表上新增唯一索引/约束前，迁移 SQL 必须包含前置重复数据冲突检查；
  - 已建库产品（`last_migrated_at` 非空）仅允许升级表结构，找不到目标库直接报错，严禁在新实例自动建空库；严禁执行 `DROP DATABASE` 或在回滚时物理删表；
  - **高增长表容量前置**：新增日志、流水、异步操作单等高增长表，必须在创建时选定分区方案（如按月 `RANGE (created_at)` 带 `_default` 分区、按年顶层独立物理表 `user_point_logs_<YYYY>`，或按 `user_id` Hash 20 分区），并配套 Worker 分区预建与超保留期清理任务（整月分区优先 `DETACH PARTITION CONCURRENTLY + DROP TABLE`，行级清理走部分索引 + `runBatchLoop` 分批删除并保护活跃/欠额锚点行）。
- **消息队列、Outbox 与异步自愈三件套**（见 ADR 0003）：
  - 常规交换机 `{prefix}.events` 与延迟交换机 `{prefix}.events.delayed`，下设 5 个共用工作队列（`platform`、`product`、`sms`、`email`、`points`），各自配独立 `.retry` / `.dead` 队列直达投递；
  - 业务事务提交后统一经 `messaging.Publisher` 发布并等待 confirm，失败自动落主库 `outbox_events`（按整数 `product_id` 关联）由 Worker `Relay` 补发；消费端在目标库同一事务内完成业务写入与 `processed_messages` 幂等落库（由 Housekeeping 定期清理 30 天前记录）；
  - **凡“先落库、后异步队列/回调推进”的业务链路**（如订单履约、外部回调、三方退款、积分异步扣退），设计阶段必须同步交付：**① Worker 定时扫描滞留单自愈协程** + **② Admin 监控排障列表与手动重推接口** + **③ `pkg/observability` 关键指标埋点**。

## 4. 质量验证、真机审计与更新记录

- **结构化日志与审计**：业务流程日志统一为 JSON（含时间、级别、服务、`request_id`、业务动作、结果、错误码、耗时，产品/消息链路含 `product_id`、`message_id`、`attempt`），严禁打印 `AppSecret`、`session_key`、私钥或支付凭证原文；Admin 写操作经 `auditAuth` 全量落审计表（新建接口须调用 `httpkit.SetAuditTargetID` 回填主键）。
- **跨平台一键门禁**：提交前执行 `task validate`；若本地未安装 `go-task` CLI（如 Windows 开发机），直接执行 1:1 等效的 **`node scripts/validate.mjs`** 或 **`powershell -ExecutionPolicy Bypass -File scripts/validate.ps1`**（禁止手写零散命令漏跑检查项）。
- **本地真机 E2E 强制门禁**：凡涉及 Atlas 数据库迁移、订单/支付/退款/优惠券/会员积分账务状态机、RabbitMQ 消费与定时清理任务的变更，交付前必须按 `.agents/skills/local-e2e-audit/SKILL.md` 执行本地真实 PostgreSQL / Redis / RabbitMQ 迁移与全链路验证；仅当外部基础设施客观不可达时，方可跳过并在 `docs/CHANGELOG.md` 显式披露未执行原因与上线前补偿步骤。
- **核心变更同步清单**：每次核心变更必须在同一提交更新 `docs/CHANGELOG.md`（倒序 `## [YYYY-MM-DD] 业务域 — 标题`，写明需求编号、变更范围、API/数据/权限/消息影响、验证、流程日志与性能影响、风险和回滚），并按需同步 `docs/features/<domain>.md`、`docs/00_project_map.md` 与前后端业务域 README。
