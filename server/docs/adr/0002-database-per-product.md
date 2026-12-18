# ADR 0002：主库与按产品独立分库（Database-per-Product）及单产品维护通知

## 状态

Accepted

## 背景

随着平台接入多个独立产品线，若所有产品的业务数据混存在单一数据库中，未来单个产品数据量增长后难以拆分为独立数据库实例或独立系统。同时，不同产品需要具备独立维护窗口控制能力，且在产品子库停机维护或迁移期间仍能向客户端稳定返回维护提示。

## 决策

1. **控制面主库与数据面产品子库分离**：
   - **主库（`server/data/default/ent/schema/`）**：仅存放平台管理数据（管理员、权限组、会话、登录/操作日志）、产品元数据（`products`）、单产品维护通知（`maintenance_notices`）、失败兜底 Outbox（`outbox_events`）与平台消息幂等表（`processed_messages`）。
   - **产品子库（`server/data/product/ent/schema/`）**：每个产品拥有独立数据库 `prod_<product_key>`（`product_key` 严格符合 `^[a-z][a-z0-9_]{1,31}$`，创建后不可变），所有产品子库共享一致的公共表结构（首批为 `users` 与 `processed_messages`）。
2. **受控异步建库与统一迁移例外**：
   - 保留“服务进程启动严禁自动迁移”与“主库仅由 `task migration:run -- --scope=master` 迁移”的约束。
   - 新增受控例外：仅允许 `data/product.Provisioner` 在 Worker 消费 `platform.product.provision_requested` 或执行 `task migration:run -- --scope=products` 时，使用独立高权限连接（`provision_source`）在 `pg_database` 检查后执行 `CREATE DATABASE "<db>" ENCODING 'UTF8'`（忽略并发 `42P04`）与产品公共 Ent `Schema.Create`。
   - **防误改建空库保护**：凡已建库成功过的产品（`last_migrated_at` 非空），Provisioner 与 `cmd/migrate` 仅执行表结构升级，绝不执行 `CREATE DATABASE`；若目标实例缺失该库则直接报错。
   - 本架构不提供删库能力，严禁在代码中执行 `DROP DATABASE`。
3. **独立数据库配置由配置文件完全驱动（方案 A）**：
   - 主库 `products` 表不存储数据库地址、账号或密码。
   - 配置文件在 `data.product.default` 定义公共实例配置，在 `data.product.overrides.<product_key>` 按产品标识覆盖独立实例配置（未填连接池参数继承 `default`）。
   - `admin` / `api` 不持有 `provision_source`；`worker` 与 `migrate` 启动时强制校验 `default` 与所有 `overrides` 均配置 `provision_source`。各进程启动时按实例分组自检已建库产品是否位于当前配置指向的实例。
4. **产品库连接池复用（`ProductDBManager`）**：
   - `admin`、`api`、`worker` 统一经 `ProductDBManager` 按整数 `productId` 懒加载并缓存各产品库连接池（`singleflight` 防并发重复建池），配合 `max_open_conns`、`max_idle_conns`、`conn_max_idle_time`、`conn_max_lifetime` 与 `max_cached_pools` LRU 淘汰机制回收闲置连接；`provision_source` 建库连接不入缓存，用完即关。
   - **淘汰延迟关闭与跨进程状态感知**：LRU 淘汰与主动 `Evict` 均采用默认 30 秒宽限期延迟关闭旧连接池（进程退出 `Close()` 时立即回收），避免切断在途请求或事务；`Get` 命中本地连接池时仍经缓存校验产品元数据状态，产品停用或删除时自动移除并延迟关闭本地连接池，确保 Worker 等无 HTTP 中间件的进程也能跨实例及时感知停用。
5. **外部标识与内部整数 ID 分离**：
   - 外部 HTTP 请求统一通过 Header `X-Product-Key` 传入产品标识，经 `ResolveProduct` 中间件校验产品存在且 `status == ready` 后转换为整数 `productId` 写入上下文；服务内部、消息体、Outbox、连接池缓存一律使用整数 `productId`。未配置 Redis 时，本地回退缓存采用有界 LRU（默认上限 1024 条）并自动清理过期空值占位，防止随机非法探测导致内存无限增长。
6. **单产品唯一维护通知**：
   - 主库 `maintenance_notices` 通过整数 `product_id` 关联产品，同一产品同一时刻最多开启 1 条（冲突返回 `409 MAINTENANCE_ALREADY_ACTIVE`，开启中禁止删除返回 `409 MAINTENANCE_ACTIVE_PROTECTED`）。
   - 用户端 `/api/v1/*` 业务接口（健康检查除外）挂载 `ResolveProduct → CheckProductMaintenance`（按 `product_id` 优先查询 Redis 共享缓存：维护中 30 秒、非维护空值 5 秒且写后主动失效；未配 Redis 回退本地 3 秒内存缓存），在连接产品子库之前直接返回 `503 SERVICE_MAINTENANCE`（含维护文案与时间信息），其他未维护产品与管理后台完全不受影响。

## 影响

- 新增第二套 Ent 模型目录 `server/data/product/ent/schema/`，需同步扩展 `Taskfile.yml`（`ent:generate:product`）与架构边界校验脚本。
- 新增独立配置产品前，运维须先更新所有进程的 `data.product.overrides` 并重启，再在后台创建产品；已有产品搬迁实例须遵循“停用 → 导出导入 → 修改配置并重启 → 启用”流程。
- 多实例部署时，需按 PostgreSQL 实例分别核算所有进程的连接池上限，确保不超过各实例 `max_connections`。

## 风险与回滚

- **风险**：Ent `Schema.Create` 仅执行增量变更，不自动删除列或索引；破坏性表结构变更必须另行评审 ADR 并通过受控脚本执行。
- **回滚**：回滚应用代码即可；主库新增表与已创建的产品子库均保留不删，不影响原有管理员与 RBAC 功能。
