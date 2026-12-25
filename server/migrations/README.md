# Atlas 版本化数据库迁移目录（`server/migrations`）

## 目录职责

本目录是项目 PostgreSQL 双库架构的**唯一 DDL 迁移真相源**，由 [Atlas](https://atlasgo.io/) 统一管理全部表结构、索引、约束与分区父表变更（Ent 仅保留作为 Go 业务层的类型安全 CRUD 查询引擎，严禁再调用 `client.Schema.Create`）。

## 子目录结构

- `master/`：唯一主库（`<db_prefix>master`）的版本化 SQL 迁移文件与 `atlas.sum` 校验和。
- `product/`：全部产品子库（`<db_prefix><product_key>`）共享的版本化 SQL 迁移文件与 `atlas.sum` 校验和（含 `source_event_logs`、`user_operation_logs` 按月声明式分区父表）。
- `embed.go`：通过 Go `embed.FS` 将双库迁移目录内嵌至二进制，供 `pkg/atlasmigrate` 运行时释放到临时目录并交由 `atlasexec`（`atlas migrate apply`）执行，消除进程启动工作目录路径依赖。

## 变更流程规范

1. 新增表、修改字段或索引时，在对应 `master/` 或 `product/` 目录新增带时间戳前缀的 `.sql` 文件（或使用 `atlas migrate diff` 生成），禁止修改已发布的存量迁移文件。
2. 每次改动迁移 SQL 后，必须运行 `task atlas:hash`（或 `atlas migrate hash --dir file://migrations/<scope>`）更新 `atlas.sum`。
3. 同步更新对应的 Ent Schema 与 `task ent:generate`（仅保持 Go 读写代码与数据库列一致）。
4. 禁止在迁移 SQL 中编写 `DROP DATABASE` 或不可逆删表语句；月度子分区的动态预建与过期清理归属 Worker 定时任务，不写入静态迁移文件。
