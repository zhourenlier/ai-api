# AI 开发约束

## 开始前

- 先阅读 `docs/00_project_map.md`（项目全局目录架构与核心文件索引）、**`docs/features/README.md`（重要功能性需求本地归档索引，改动相关业务域前必读对应功能规格文档）**、**`docs/AI_PITFALLS.md`（AI 开发踩坑防呆规则库，新会话必读并严禁重犯）**、`OPS_DEVELOPMENT_RULES.md`、`server/docs/architecture.md`、相关 `server/docs/adr/`（ADR 0001~0004）以及 `server/docs/`、`frontend/docs/` 需求与契约文档。
- `server/third_party/openapi/openapi.yaml` 是唯一 API 契约；前端双应用（`apps/admin`、`apps/web`）完全物理隔离，且只能经各自私有 `@project/api-client` 调用服务，严禁手写 `fetch`/`axios` 或跨应用导入。
- 需求、权限、异常路径或验收标准不明确时，先补文档并取得确认。
- **重要功能需求强制本地留存**：凡新增或重构重要功能性需求（新业务模块、核心认证/支付/消息链路、多端互通规则、关键数据表结构或状态机），**严禁仅将需求决策与设计方案留在聊天记录或会话临时文件中**，必须在仓库本地 `docs/features/<domain>.md` 生成或更新正式需求与架构规格文档（写明已确认业务决策、数据模型与唯一约束、接口与权限、边界降级与防呆规则），并同步登记到 `docs/features/README.md`、`docs/01_requirements.md` 及前后端 `docs/domains/<domain>/README.md`，确保后续任意新会话 AI 启动时可直接读取完整上下文。

## 分层、模块化封装与文档注释红线

- 后端 HTTP 服务只允许 `cmd → internal/server → api/router → api/v1 → internal/biz → internal/repository → data/pkg` 单向依赖；`pkg`、`services/common` 不得依赖业务服务、数据层或 Ent；Worker 消费管线（`services/worker/consumer`、`relay`、`purge`）不得直接依赖 Ent 或具体数据实现，持久化经窄接口注入。
- **高内聚模块化封装**：按单一职责以子目录（子包）或独立单文件封装，严禁巨石文件、万能类或跨层耦合；允许并鼓励清理废弃代码与空壳目录，保持仓库始终贴合最新架构。
- **每个模块必须有中文介绍**：每个非空目录必须维护中文 `README.md`（说明职责、暴露能力、依赖边界与禁止事项）；每个手写 Go 包必须包含中文包注释（`// Package xxx ...`）；每个前端核心 `.ts` 模块文件顶部必须有中文模块说明。
- **每个方法必须有中文备注**：全仓库所有手写 Go 函数与方法（覆盖 `conf`、`pkg`、`data/default`、`data/product`、`services/*`、`cmd`，仅排除 Ent/Wire 生成代码与测试文件）以及前端导出函数/Store Action/Composable 方法，必须紧邻声明提供清晰的中文职责备注；禁止“处理逻辑”、“业务逻辑”、“TODO”等空泛套话。

## 代码规模、复杂度与高内聚拆分红线

- **服务端（Go）量化上限**（豁免 `ent/`、`wire_gen.go`、`tests/`、`*_test.go`）：
  - 单 `.go` 文件总行数 **≤ 700 行**（且严格遵循**单文件独立业务原则**：每个文件仅承载单一独立业务聚合或单一职责，禁止跨业务混写）；单函数/方法行数 **≤ 120 行**；
  - 函数参数个数：普通函数/方法 **≤ 6 个**（含 `ctx`，不含 receiver），超过必须封装为 `XxxInput` / `XxxRequest` 结构体；依赖注入/Wire 构造函数 `New*` **≤ 12 个**；
  - 控制流嵌套深度（`if`/`for`/`switch`/`select`）**≤ 4 层**，超过必须使用卫语句（early return）或子函数展平；
  - 单目录手写 `.go` 文件 **≤ 20 个**，超过按子域拆子包并维护中文 `README.md`。
- **前端（Vue 3 + TypeScript，Admin & Web）量化上限**（豁免 `api-client/src/generated/`、`*.d.ts`、`*.spec.ts`）：
  - 单 `.vue` 文件总行数 **≤ 1000 行**，其中 `<script>` **≤ 350 行**（超出必须抽离同目录 `useXxxPage.ts`）、`<style>` **≤ 250 行**（超出外置独立 `.css`）；
  - 单 `.ts` 文件总行数 **≤ 800 行**；普通函数行数 **≤ 120 行**（`use*` / `create*` 顶层组装或工厂函数 **≤ 300 行**）；
  - 函数参数个数 **≤ 5 个**（超出改为具名 options 对象）；控制流嵌套深度（`if`/`for`/`while`/`switch`/`try`）**≤ 4 层**。
- **高内聚与反绕过红线**：
  - **单文件独立业务原则**：每个 `.go` / `.ts` / `.vue` 文件必须围绕单一独立业务聚合或页面职责，严禁将不相关业务拼凑在同一文件中，严禁创建 `utils.go`、`helpers.go`、`misc.go`、`utils.ts`、`helpers.ts`、`misc.ts` 等万能杂物桶文件；
  - 当 `.vue` 的 `<script setup>` 超过 150 行时，须按固定顺序组织：`依赖导入 → 类型/Props/Emits → 响应式状态 → 计算属性 → 业务方法 → 生命周期`；
  - 严禁通过压缩超长单行或删除中文注释来规避行数限制；以上规则由 `check-code-limits.go` 与 `check-frontend-limits.mjs` 自动阻断。

## 双库架构与产品上下文

- PostgreSQL 是唯一关系数据库（驱动统一使用 `pgx/v5/stdlib` + Ent `dialect.Postgres`），由外部运维提供（禁止引入 MySQL 驱动、Docker/Compose 或生产进程启动时自动迁移）。Redis 统一经 `server/pkg/redisx` 封装用于高频查询缓存与核心操作分布式锁（禁止业务层或数据层直接导入 `go-redis`，Key 必须经 `pkg/redisx/keys/` 按业务域集中构造，缓存读取异常必须降级回源数据库）。
- **双 Ent 模型目录**：
  - 主库 `server/data/default/ent/schema/`：仅存平台管理（管理员、权限组、会话、审计日志）、产品元数据（`products`）、单产品维护通知（`maintenance_notices`）、失败兜底 Outbox（`outbox_events`）与平台消息幂等表（`processed_messages`）。
  - 产品子库 `server/data/product/ent/schema/`：存放所有产品共享的业务表（如 `users`）与产品消息幂等表（`processed_messages`）。
  - 生成的 `ent/` 与 `wire_gen.go` 代码严禁手改。
- **受控建库与迁移**：主库迁移仅由 `task migration:run -- --scope=master` 显式执行；产品子库建库与公共表结构迁移仅允许由 `data/product.Provisioner` 在 Worker 建库流程或 `cmd/migrate --scope=products` 中执行。已建库成功过的产品（`last_migrated_at` 非空）只升级表结构，严禁在新实例上自动建空库。严禁执行 `DROP DATABASE`。
- **独立数据库配置（配置文件驱动）**：`products` 表不存数据库地址或密码；独立配置完全由配置文件 `data.product.overrides` 按 `product_key` 指定，未配置时使用 `data.product.default`。所有产品库连接必须经 `ProductDBManager` 按整数 `productId` 复用连接池，禁止每条请求/消息新建连接；建库高权限账号（`provision_source`）仅配置给 Worker 与 migrate，且用完即关不入池。
- **产品标识与单产品维护拦截**：外部请求通过 HTTP Header `X-Product-Key` 传入产品标识，经独立中间件 `ResolveProduct` 校验后转换为整数 `productId`（服务内部传递、消息体、Outbox、连接池缓存一律使用整数 `productId`）。用户端 `/api/v1/*` 业务接口（健康检查除外）必须按 `ResolveProduct → CheckProductMaintenance` 顺序挂载；同一 `product_id` 同一时刻最多开启 1 条维护通知，开启后返回 `503 SERVICE_MAINTENANCE` 且不连接该产品子库。

## 消息队列与失败兜底 Outbox

- 业务事务提交后，统一经 `messaging.Publisher` 直连发布 RabbitMQ 并等待 publisher confirm（禁止业务代码直接调用底层 Transport）。
- 发布失败或消费者投入重试队列失败时，由 `messaging.Publisher` 自动写入主库唯一 `outbox_events` 表（按整数 `product_id` 关联，不扫描产品库），并记录结构化错误日志与指标；不得回滚已提交业务事务或向客户端伪造失败。
- Worker 内置 `Relay` 负责扫描主库 Outbox 补发（两阶段短事务 `FOR UPDATE SKIP LOCKED` + 指数退避，超上限标记 `dead` 并告警），内置 `PurgeScheduler` 每周一 03:00 经 PostgreSQL 咨询锁分批清理超过保留期的 `sent` 记录（保留 `pending` 与 `dead`）。
- 单一 topic 交换机 `{prefix}.events`，分 `platform` 与 `product` 两个共用队列（路由键 `platform.<实体>.<动作>`、`product.shared.<key>.<实体>.<动作>` 及预留拆队列用的 `product.dedicated.<key>.<实体>.<动作>`），每个队列拥有独立 `.retry` / `.dead` 队列并通过默认交换机直达，避免重试二次广播。产品消息消费者按 `productId` 连接对应产品库，并在同库事务内完成业务处理与 `processed_messages` 幂等写入。

## 状态码、错误码与核心变更同步

- 响应信封固定为 `{ code, message, data, requestId }`。HTTP 状态码仅使用 `200/201/202/400/401/403/404/409/500/503`；业务 `code` 与消息错误码统一采用 `UPPER_SNAKE_CASE` 语义码，且消息错误码必须明确绑定投递去向（ACK / RETRY / DLQ / OUTBOX）。
- 不得提交密钥、真实配置、构建产物或依赖目录；不得绕过类型检查、测试、格式化、契约或生成代码校验。
- 核心变更（业务能力、接口、数据模型、权限、配置、流程日志、错误码及性能关键路径）必须在同一提交中同步更新契约、**本地功能需求规格（`docs/features/<domain>.md` 及 `docs/features/README.md` 索引）**、前后端业务域文档（`server/docs/domains/`、`frontend/docs/domains/`）、测试、流程日志说明、性能分析和 `docs/CHANGELOG.md`（使用 `## [YYYY-MM-DD] 业务域 — 标题`）；凡涉及目录增删、核心文件/模块变更、新增数据表、服务、队列、路由或共享枚举时，必须同步更新 `docs/00_project_map.md`。
- 提交前运行 `task validate`。未执行的检查及原因也必须写入 `docs/CHANGELOG.md`。
