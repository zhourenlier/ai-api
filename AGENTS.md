# AI 开发约束（全局红线总纲）

> **职责边界**：本文件仅保留每次会话必须强制遵守的**最高优先级硬红线摘要**；完整阶段门禁与架构细则见 `OPS_DEVELOPMENT_RULES.md`，实战反例见 `docs/AI_PITFALLS.md`，资金/账务/高增长表治理见 `docs/rules/payment-and-ledger.md`。修改规则时保持分层单一真源，禁止两边机械复制大段细则。

## 1. 开始前必读与需求落盘

- 动手前按需阅读：`docs/00_project_map.md`（全局架构地图）、**`docs/features/README.md`（业务域规格索引，改业务前必读对应功能文档）**、**`docs/AI_PITFALLS.md`（踩坑防呆铁律，严禁重犯）**、`docs/rules/README.md`（专项领域规则）、`OPS_DEVELOPMENT_RULES.md`、`server/docs/architecture.md` 及相关 `server/docs/adr/`（ADR 0001~0008）。
- `server/third_party/openapi/openapi.yaml` 是唯一 API 契约；前端双应用（`apps/admin`、`apps/web`）完全物理隔离，仅允许经各自私有 `@project/api-client` 调用接口，严禁手写 `fetch`/`axios` 或跨应用导入。
- 需求、权限、异常路径或验收标准不明确时，先补文档并取得确认。
- **重要功能需求强制本地留存**：新增或重构核心业务模块、认证/支付/积分/消息链路、多端互通、数据表或状态机时，**严禁仅留在会话上下文中**，必须落盘 `docs/features/<domain>.md` 并同步 `docs/features/README.md`、`docs/01_requirements.md` 及前后端 `docs/domains/<domain>/README.md`。

## 2. 分层、公共封装优先与注释/规模门禁

- **单向依赖**（`check-import-boundaries.go`）：HTTP 服务（`api`、`admin`、`common`）只允许 `cmd → internal/server → api/router → api/v1 → internal/biz → internal/repository → data/pkg`；`model` 零外部依赖；`pkg`（含 `pkg/httpmw`）禁止依赖 `data/*`、Ent 或业务服务；Worker `consumer`/`relay`/`purge` 禁止直接依赖 `data/*` 或 Ent（经 `adapter_*.go` 窄接口注入）；Repository 严禁向 `biz` 泄漏 `*ent.*` 指针。
- **常量唯一化与公共封装优先**（`check-handler-conventions.go` & `check-frontend-conventions.mjs`）：
  - **禁止裸字符串上下文键**：`gin.Context.Set/Get*` 严禁手写字符串字面量（统一定义为跨包唯一导出常量，如 `httpx.RequestIDKey`、`httpkit.AuditTargetIDKey`）；`context.WithValue` 严禁使用裸字符串键（统一定义包私有 key 类型，如 `type xxxCtxKey struct{}`）；生产代码严禁直接使用 `time.Local`（统一使用 `conf.Analytics.Location()`，见 ADR 0004）。
  - **禁止重复造轮子**：后端 Handler 必须复用 `httpx.ParsePathID` / `RequirePositivePathID` / `ParsePage`（`pageSize<=100` 统一截断）、`httpmw.RequireProductContext` / `RequireUserPrincipal`、管理端 `admin/api/v1/httpkit`；缓存读穿优先用 `redisx.GetOrLoad`（删除用 `DeleteDetached` 且全局池变更须级联失效所有引用产品缓存）；JSONB 配置用 `getJSONSetting[T]`；产品库打开复用各仓储包唯一 `OpenProductDB`；Worker 遍历产品库与分批循环统一用 `forEachReadyProductDB` / `runBatchLoop`。
  - **前端交互与跨端复用**：Admin 二次确认优先用 `runWithConfirm` / `runWithPrompt`（直调 `ElMessageBox` 必须同时静默忽略 `'cancel'` 与 `'close'`）；所有产品作用域模块必须 `watch(currentProductKey)` 自动刷新；Web PC/Mobile 必须共享同一业务 Composable，仅在视图/样式层分离。
- **路由按授权信任边界分组**：
  - `api` 按 `SystemPublic / Public / OptionalAuth / RequiredAuth` 分组，必登组在组级将 `RequireUserAuth` 置于 `CryptoTransport` 之前，**严禁在单条路由挂 `requireAuth` 或在公开路由混用登录与绑定**；
  - `admin` 按 `Public / PlatformAuth / ProductScopedAuth` 分组，所有写路由（`POST`/`PATCH`/`DELETE`）强制经 `middlewares.auditAuth(...)` 单点绑定权限码与操作审计；高危写操作（如积分核减、退款）必须设独立权限码。
- **全量中文介绍与备注**（`check-docs.mjs` & `check-business-comments.go`）：核心代码包与业务模块非空目录必须有中文 `README.md`（自解释资源/类型/测试/迁移/部署/工具目录如 `tests`/`assets`/`styles`/`icons`/`types`/`enums`/`generated`/`public`/`__snapshots__` 及 `.github`/`.githooks`/`scripts`/`templates`/`third_party`/`server/{migrations,deploy,tests}`、`server/services/*/tests` 自动豁免）；每个手写 Go 包与前端核心 `.ts` 文件顶部必须有中文模块说明；所有手写 Go 函数/方法与前端导出函数必须紧邻声明写明具体中文职责备注（禁空泛套话）。
- **代码规模与反杂物桶上限**（`check-code-limits.go` & `check-frontend-limits.mjs`）：
  - **Go**（豁免 `ent/`、`wire_gen.go`、`tests/`、`*_test.go`；测试文件统一集中于 `server/tests/` 或 `server/services/<service>/tests/`，严禁散落业务目录）：单文件 ≤ 700 行（单文件单一独立业务）、单函数 ≤ 120 行（声明式路由 `services/{admin,api,common}/api/router*.go` 豁免）、普通函数参数 ≤ 6 个（`New*` ≤ 12 个）、控制流嵌套 ≤ 4 层；单目录手写 `.go` ≤ 20 个仅强制校验 `pkg/**`、`data/{default,product}/<subpkg>`、`services/{admin,api,common}/{api/v1,internal/{biz,repository,server}}/<subpkg>` 与 `services/worker/{consumer,relay,purge}`（顶层平铺目录及 `model`/`conf`/`cmd` 等放开）。
  - **前端**（豁免 `generated/`、`*.d.ts`、`*.spec.ts`）：单 `.vue` ≤ 1000 行（`<script>` ≤ 350 行、`<style>` ≤ 250 行）、单 `.ts` ≤ 800 行（`packages/api-client/src/types.ts` 及 `types/*.ts` 纯类型汇总文件豁免）、普通函数 ≤ 120 行（`use*`/`create*` ≤ 300 行）、参数 ≤ 5 个、嵌套 ≤ 4 层。
  - 严禁 `utils/helpers/misc` 万能杂物桶文件；严禁压单行或删中文注释绕过门禁；生成的 `ent/`、`wire_gen.go`、`generated.ts` 严禁手改。

## 3. 双库、Atlas 版本化迁移、MQ/Outbox 与容量治理

- **外部托管基础设施**：PostgreSQL（`pgx/v5/stdlib`）、Redis（唯一经 `pkg/redisx` + `pkg/redisx/keys/`，Lua 禁用 Redis 6+ 专有指令以兼容 5.x，读异常降级回源）、RabbitMQ 由外部环境提供；严禁引入 MySQL、仓库内基础设施 Compose、启动时自动迁移或将密钥打入镜像（应用镜像规范见 ADR 0008）。
- **双库隔离与 Atlas 迁移真源**（详见 ADR 0002、0005）：
  - 主库 `data/default`（平台管理、产品元数据、维护通知、全局 OAuth/支付池、唯一 `outbox_events`、`processed_messages`）与产品子库 `data/product`（各产品独立业务表与 `processed_messages`）；Ent 仅作 CRUD 查询层，**彻底禁用 `Schema.Create`**。
  - 一切表/列/索引变更必须在 `server/migrations/{master,product}/` 新增版本化 SQL（产品库同步升级 `model.ProductSchemaVersion`）并执行 `atlas:hash`；存量表新增唯一索引前必须先做数据冲突检查；线上回滚只回滚代码与配置开关，**严禁 `DROP DATABASE` 或物理删表**。
  - 产品独立库地址由配置 `data.product.overrides` 指定，连接统一经 `ProductDBManager` 按整数 `productId` 复用（建库高权限账号 `provision_source` 仅限 Worker/migrate 用完即关不入池）；C 端业务路由按 `ResolveProduct → CheckProductMaintenance` 挂载（维护中返 `503 SERVICE_MAINTENANCE` 且不连子库）。
- **MQ、Outbox 与异步自愈三件套**（详见 ADR 0003）：
  - 事务提交后统一经 `messaging.Publisher` 发布（支持 `{prefix}.events` 与延迟交换机，五工作队列 `platform`/`product`/`sms`/`email`/`points` 各配独立 `.retry`/`.dead`），失败自动落主库 `outbox_events` 并由 Worker `Relay` 补发，不得回滚已提交业务事务。
  - **异步落库链路强制配齐三件套**：① Worker 周期扫描滞留单自动自愈重推；② Admin 排障列表与手动重推补偿接口；③ `pkg/observability` 运行指标埋点。
  - **高增长表容量前置**：新建日志/流水/操作单等高增长表，必须在设计阶段明确分区策略（按月/按年时间分区或按 `user_id` Hash 分区）、保留期、Worker 分批/分区卸载清理任务（`forEachReadyProductDB` + `runBatchLoop` + 咨询锁）及受保护不可删行规则。

## 4. 资金、账务、并发与第三方安全底线（详见 `docs/rules/payment-and-ledger.md`）

- **定点整数与并发事务**：金额（分）与积分（`PointAmount = BIGINT × 100`）一律使用整数定点，超精度返 `400` 拒绝；PostgreSQL `23505` 冲突重试必须写在 `WithTx` **外层**；状态推进 `UPDATE` 必须校验影响行数，并发回调获 `FOR UPDATE` 行锁后必须二次幂等查重。
- **两阶段状态机与幂等/安全**：调用三方扣款/退款前先落“处理中”状态（明确失败原子回退，不确定交由 Worker 对账）；写账务具备 `idempotency_key`（异参复用返 `409 IDEMPOTENCY_KEY_CONFLICT`）；Webhook 区分“记录不存在返 `200` 止重试”与“DB 瞬时故障返 `500` 促重试”，并强制验签 + 时间戳防重放 + 商户号校验；外呼 Webhook 禁 30x 并拦截私网/云元数据 IP，`returnUrl` 严格白名单；密钥一律 AES-GCM 加密存储且接口仅回 `hasXxx`。

## 5. 状态码、全套变更同步与验证门禁

- 响应信封固定 `{ code, message, data, requestId }`；HTTP 状态码仅限 `200/201/202/400/401/403/404/409/429/500/503`（`429` 仅限 `RATE_LIMITED`/`QUOTA_EXCEEDED`），业务码与绑定去向的消息错误码统一 `UPPER_SNAKE_CASE`。
- 核心变更须在同一提交同步：OpenAPI 与双端生成 SDK、`docs/features/<domain>.md`（及索引）、前后端 `docs/domains/`、`docs/00_project_map.md`（涉及目录/表/队列/路由/枚举/门禁变更时）、单元/契约测试、流程日志与性能文档，以及 `docs/CHANGELOG.md`（`## [YYYY-MM-DD] 业务域 — 标题`）。
- **提交前一键验证**：运行 `task validate`；在未安装 `task` CLI 的 Windows/跨平台环境直接运行等效的 **`node scripts/validate.mjs`**（或 `powershell -ExecutionPolicy Bypass -File scripts/validate.ps1`）。凡涉及数据库迁移、资金/积分账务或 MQ 消费链路的变更，必须调用 `local-e2e-audit` 技能完成本地真机联调（若外部基础设施不可达，须在 `CHANGELOG.md` 明确记录原因）。
