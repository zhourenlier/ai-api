# ADR-0005: 数据库迁移从 Ent 自动对比演进至 Ent + Atlas 版本化迁移

- 状态：已规划（待全量业务开发完成后正式切换）
- 日期：2026-12-24
- 关联规格：[database-versioned-migration.md](file:///e:/wwwroot/zhourenlier/new/docs/features/database-versioned-migration.md)

## 背景

项目当前采用 PostgreSQL 双库架构（唯一主库 + 每产品独立子库），依赖 `entgo.io/ent v0.14.6` 的 `client.Schema.Create(ctx)` 在运行时进行声明式结构对比，并在主库和产品子库分别维护 `premigrate.go` 处理存量字段类型转换与数据搬迁。

该方式在项目早期高频迭代阶段效率极高，但在未来进入正式运营与大表阶段后存在以下硬伤：

1. `Schema.Create(ctx)` 默认在单个事务内执行 DDL，生成的 `CREATE INDEX` 不带 `CONCURRENTLY`，大表加索引会持有 `SHARE` 锁阻塞全部写入；
2. 缺乏版本历史表，每次升级都依赖运行时反射对比与 `premigrate.go` 重复探查 `information_schema`，难以在 PR 阶段精确审阅上线 SQL，也不利于多产品子库失败后的断点续传；
3. 大表改列类型、加约束或数据回填缺乏统一的非事务与 `lock_timeout` 管控机制。

## 决策

确定采用 **两阶段演进方案**，最终切换为 **Ent Schema + Atlas 版本化迁移（Versioned Migrations）**：

1. **阶段一（全量开发期）**：保持现有 `Schema.Create(ctx)`，不引入版本 SQL 文件的维护摩擦；同时要求索引命名稳定、不依赖启动自动迁移。
2. **阶段二（全量开发完成、上线/上量前）**：
   - 继续保留 `server/data/default/ent/schema/` 与 `server/data/product/ent/schema/` 为唯一数据模型真源，开启 `--feature sql/versioned-migration`；
   - 新增 `server/atlas.hcl` 及双套独立迁移目录 `server/data/default/migrations/`、`server/data/product/migrations/`（含 `atlas.sum` 完整性校验）；
   - 主库与每个产品子库各自维护一张 `atlas_schema_revisions` 迁移历史表；主库 `products.schema_version` 同步记录最新已应用版本号作为展示摘要；
   - 生产执行继续收口在 `server/cmd/migrate` 与 `Provisioner` 中（通过 `embed.FS` 内嵌迁移目录，支持 `--baseline` 存量打标、`--atlas:txmode none` 非事务 `CREATE INDEX CONCURRENTLY` 与 `lock_timeout`），不强制要求生产服务器安装外部 CLI；
   - 同步清理开发期遗留的 `premigrate.go`，并在 CI 增加 `atlas.sum`、Schema 漂移与在线 DDL 安全门禁。

## 备选方案对比

1. **继续永久使用 `Schema.Create(ctx)` + 人工线上预建索引**：
   - 缺点：强依赖人工记忆与线下操作，多产品子库数量增长后极易遗漏或索引名不一致导致误锁表，无法形成可审计的自动化发布流水线。
2. **彻底放弃 Ent Schema，改用纯手写 SQL（如 `goose` / `golang-migrate`）**：
   - 缺点：需要同时维护 Ent Schema 与手写建表 SQL 两份定义，容易漂移且丧失 Ent + Atlas 自动 Diff 生成增量 SQL 的红利。
3. **立即在开发早期切换版本化迁移**：
   - 缺点：当前业务表结构仍在高频演进，过早切换会产生大量无意义的中间迁移文件并增加分支合并冲突成本。

## 影响与约束

- 切换前：不改动现有运行时迁移代码，严格遵循 [database-versioned-migration.md](file:///e:/wwwroot/zhourenlier/new/docs/features/database-versioned-migration.md) 第 3 节的开发防呆约定。
- 切换时：按该文档第 4 节的 5 步 Checklist 生成基线、对存量库执行 `--baseline` 打标、切换执行器并补齐 CI 门禁。
- 切换后：大表索引与约束变更必须遵循第 5 节的 `CONCURRENTLY`、`lock_timeout` 与 Expand & Contract 红线。
