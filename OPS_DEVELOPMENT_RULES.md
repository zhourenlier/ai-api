# OPS 开发规则

## 阶段门禁

| 阶段 | 必需产物 | 通过标准 |
| --- | --- | --- |
| 需求确认 | 本地功能需求文档（`docs/features/<domain>.md` + 索引） | 目标、已确认业务决策、边界、角色权限、单产品/平台归属、失败路径和验收标准持久化落盘，供后续新会话 AI 直接读取 |
| 架构与接口 | ADR、OpenAPI、接口文档、计划 | 版本、鉴权、错误码、状态码、分页、分库边界和依赖方向明确 |
| 实现 | 模块化分层代码、中文备注、目录 README | 通过单向依赖、模块化封装、全量中文注释与双库边界校验 |
| 测试联调 | 单元/集成测试、流程日志、性能分析 | 代码、契约、成功/拒绝/异常日志、Outbox 与多库连接池容量门禁通过 |
| Review | 更新日志、风险、回滚、验证证据 | 计划、实现、验证和回滚说明一致 |

## 服务架构、模块化封装与 AI 开发边界

- HTTP 服务依赖只能沿 `cmd → internal/server → api/router → api/v1 → internal/biz → internal/repository → data/pkg` 向下流动；`pkg`、`services/common` 不得依赖业务服务、数据层或 Ent；Worker 消费/补发/清理模块（`consumer`、`relay`、`purge`）禁止依赖 Ent、Data 或 HTTP，持久化经窄接口注入。
- `internal/server` 只创建 Gin engine、挂载中间件并调用路由注册；`api/router.go` 只组织路径、路由组和中间件；`api/v1` 只做 HTTP 绑定、上下文读取与响应转换，三者不得调用数据 Provider 或 Ent。
- 中间件必须单一职责分离：
  - `Authenticate` 只验证 Bearer JWT 与会话并写入 Principal；
  - `Authorize(permission)` 只读取 Principal 并校验权限码；
  - `ResolveProduct` 只读取 `X-Product-Key`、校验产品 `ready` 状态并将含整数 `ID` 的 `ProductContext` 写入上下文；
  - `CheckProductMaintenance` 只按 `ProductContext.ID` 校验该产品是否开启维护通知，开启则返回 `503 SERVICE_MAINTENANCE` 且不连接产品子库。
- `biz` 按业务模块定义 `XxxUsecase`，只依赖本服务 Repository；`repository` 按模块定义 `XxxRepository`，只组合表级 Provider 或 Operate Provider。各层 `provider.go` 只允许聚合 Wire ProviderSet。
- 共享 HTTP 服务能力必须放入 `server/services/common` 并经 ProviderSet 注入；禁止保留 `internal/service`、单体 `Handler`、单体 `Service`、跨模块万能 Repository 或废弃空壳目录。
- **模块化封装**：每个功能域按职责拆分为清晰子目录（子包）或独立单文件，避免巨石文件与职责混杂；重构时应同步清理历史冗余目录与死代码。
- **全量中文备注与模块介绍**：
  - 每个非空源码目录必须维护中文 `README.md`（写明职责、对外接口、依赖边界与禁止事项）；
  - 每个手写 Go 包顶部必须提供中文包级介绍注释（`// Package xxx ...`），前端核心 `.ts` 模块文件顶部须有中文模块说明；
  - 后端 `conf`、`pkg`、`data/default`、`data/product`、`services/*`、`cmd` 下**所有手写函数与方法**（排除 `ent/` 生成目录、`wire*.go` 与 `*_test.go`）以及前端导出函数/方法，必须紧邻声明提供清晰的中文职责备注；涉及认证、授权、产品解析、维护拦截、连接池、事务、审计、Outbox、建库 DDL、幂等或错误映射时必须说明关键约束，由 AST/Lint 校验阻断缺失或空泛备注。
- **代码规模、复杂度与高内聚拆分红线**（由 `check-code-limits.go` 与 `check-frontend-limits.mjs` 自动化门禁强制校验）：
  - **服务端 Go**（豁免 `ent/`、`wire_gen.go`、`tests/`、`*_test.go`）：单文件 **≤ 700 行**且严格遵循**单文件独立业务原则**（单文件只承载单一独立业务聚合/职责，禁止跨业务混写）；单函数/方法 **≤ 120 行**；普通函数参数 **≤ 6 个**（超过必须封装 `XxxInput`/`XxxRequest` 结构体）、`New*` 构造函数 **≤ 12 个**；控制流嵌套（`if`/`for`/`switch`/`select`）**≤ 4 层**；单目录手写 `.go` 文件 **≤ 20 个**。
  - **前端 Vue 3 + TS**（豁免 `generated/`、`*.d.ts`、`*.spec.ts`）：单 `.vue` 文件 **≤ 1000 行**（`<script>` **≤ 350 行**、`<style>` **≤ 250 行**）；单 `.ts` 文件 **≤ 800 行**；普通函数 **≤ 120 行**（`use*`/`create*` 顶层组装函数 **≤ 300 行**）；函数参数 **≤ 5 个**；控制流嵌套 **≤ 4 层**。
  - **防杂物桶与反绕过**：禁止创建 `utils.go`、`helpers.go`、`misc.go`、`utils.ts`、`helpers.ts`、`misc.ts` 等万能杂物文件；`.vue` 中 `<script setup>` 超过 150 行须按“导入 → 类型/Props/Emits → 状态 → 计算属性 → 方法 → 生命周期”分区组织；严禁以压单行或删减中文注释方式规避行数校验。

## 双库、契约与基础设施

- OpenAPI（`server/third_party/openapi/openapi.yaml`）是前后端唯一契约来源；所有响应使用统一 `code`、`message`、`data`、`requestId` 结构。HTTP 状态码仅限 `200/201/202/400/401/403/404/409/500/503`，业务码与消息错误码统一采用 `UPPER_SNAKE_CASE` 语义码。
- PostgreSQL（`pgx/v5/stdlib`）、Redis（经 `pkg/redisx` 统一封装）和 RabbitMQ 由外部运维环境提供。本仓库不包含 Docker、Docker Compose 或环境构建脚本。
- **Redis 缓存与分布式锁边界**：全仓库仅允许 `pkg/redisx` 直接导入 `github.com/redis/go-redis/v9`（由 `check-import-boundaries.go` 强校验）；所有缓存 Key 与锁 Key 必须经 `pkg/redisx/keys/` 子包按业务域统一构造并自动附加全局 `data.redis.prefix`；高频读（产品解析、单产品维护状态、热点用户）走防穿透/防击穿泛型缓存并在写操作后主动失效；高并发写（创建产品、重触发建库、单产品维护启停、用户注册防重、Worker 建库）走 `redisx.Locker` 分布式锁（Lua 原子解锁 + 长任务 Watchdog 续期）。
- **双库与受控迁移边界**（见 ADR 0002）：
  - 主库模型位于 `server/data/default/ent/schema/`，迁移仅由 `task migration:run -- --scope=master` 显式执行，服务启动严禁自动迁移；
  - 产品子库模型位于 `server/data/product/ent/schema/`，建库与公共结构迁移仅允许由 `data/product.Provisioner` 在 Worker 异步建库流程或 `task migration:run -- --scope=products` 中受控执行；
  - 已建库成功过的产品（`last_migrated_at` 非空）只允许升级表结构，找不到库时直接报错，严禁在新实例自动建空库；严禁执行 `DROP DATABASE`；
  - 产品独立数据库配置完全由配置文件 `data.product.overrides` 按 `product_key` 决定，主库 `products` 表不存连接地址与密码；产品库连接一律经 `ProductDBManager` 按整数 `productId` 复用连接池（带空闲超时与 LRU 回收）。
- **单产品维护通知**：主库 `maintenance_notices` 按整数 `product_id` 关联，同一产品同一时刻最多开启 1 条（冲突返回 `409 MAINTENANCE_ALREADY_ACTIVE`，开启中禁止删除返回 `409 MAINTENANCE_ACTIVE_PROTECTED`）；用户端 `/api/v1/*` 业务接口挂载 `ResolveProduct → CheckProductMaintenance`（优先 Redis 共享缓存：维护中 30 秒、非维护空值 5 秒且写后主动失效；未配 Redis 回退本地 3 秒内存缓存），放行健康检查与管理后台。
- **消息队列与失败兜底 Outbox**（见 ADR 0003）：
  - 单一 topic exchange `{prefix}.events`，划分 `platform` 与 `product` 两个共用队列（路由键 `platform.<实体>.<动作>`、`product.shared.<key>.<实体>.<动作>`，预留 `product.dedicated.<key>.<实体>.<动作>`），每个工作队列拥有独立 `.retry` 和 `.dead` 队列并通过默认交换机直达；
  - 业务事务提交后统一经 `messaging.Publisher` 直连发布并等待 publisher confirm（禁止绕过直连底层 Transport）；发布失败或消费者投递重试队列失败时自动写入主库唯一 `outbox_events`（以整数 `product_id` 关联），不得回滚已提交事务或伪造客户端失败；
  - Worker 内置 `Relay` 扫描主库 Outbox 补发（两阶段短事务 `FOR UPDATE SKIP LOCKED` + 指数退避，超上限标记 `dead`），内置 `PurgeScheduler` 每周一 03:00 经 PostgreSQL 咨询锁分批清理超过保留期的 `sent` 记录（保留 `pending` 与 `dead`）；
  - 消费者按事件类型分发，产品消息按 `productId` 连接对应产品库并在同库事务内写入 `processed_messages` 幂等记录后 ACK。

## 质量、日志与更新记录

- 业务流程日志必须为 JSON，至少包含时间、级别、服务、追踪 ID、业务动作、结果、错误码和耗时（产品/消息链路补充 `product_id`、`message_id`、`attempt`）；管理端关键写操作另记审计日志。
- 本地 Hook 与 CI 都调用 `task validate`。集成测试仅在 `RUN_INTEGRATION=1` 且外部依赖地址完整时执行，否则安全跳过。
- 每次核心变更必须新增或更新 `docs/CHANGELOG.md` 的带日期条目：`## [YYYY-MM-DD] 业务域 — 标题`，按日期倒序维护，并写明需求编号、范围、影响、验证、流程/性能、风险和回滚；凡涉及重要功能性需求的新增或变更，必须同步在 `docs/features/<domain>.md`（及 `docs/features/README.md`、`docs/01_requirements.md`、前后端 `docs/domains/<domain>/README.md`）留存完整本地规格文档，严禁仅留在会话临时上下文中。
