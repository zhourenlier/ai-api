# 数据库版本化迁移演进规划（Ent + Atlas）

- **需求域编号**：`DB-MIGRATION-ATLAS-001`
- **关联架构决策**：[ADR-0005: Ent + Atlas 版本化迁移演进决策](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0005-ent-atlas-versioned-migrations.md)
- **当前状态**：**已规划（待全量功能开发完成后正式切换）**
- **适用范围**：主库（`server/data/default`）、全部产品独立子库（`server/data/product`）、受控迁移 CLI（`server/cmd/migrate`）及 Worker 动态建库（`Provisioner`）

---

## 1. 背景与两阶段演进策略

当前仓库基于 `entgo.io/ent v0.14.6`（内置 `ariga.io/atlas v0.36.2` 引擎），采用 `client.Schema.Create(ctx)` 运行时声明式结构对比 + `premigrate.go` 手工幂等钩子完成迁移。

为兼顾**开发期迭代效率**与**生产大表稳定性**，确定采用两阶段演进策略：

| 阶段 | 触发时机 | 迁移引擎 | 核心目标 |
| :--- | :--- | :--- | :--- |
| **阶段一（当前）** | 全量业务功能开发期 | Ent `Schema.Create(ctx)` + `premigrate.go` | 高频改表零摩擦，避免产生大量临时碎片 SQL 文件 |
| **阶段二（目标）** | 全量开发完成、正式上线/上量前 | **Ent Schema 真源 + Atlas 版本化 SQL 迁移 + 迁移历史表** | 支持 `CREATE INDEX CONCURRENTLY` 等非事务无锁 DDL、SQL 变更可 PR 审阅、彻底消除 `premigrate.go` 堆积、多产品子库精确版本追踪与断点续传 |

---

## 2. 目标架构设计（双库隔离 + 迁移历史表）

### 2.1 模型真源与目录规划

继续保持 Ent Schema 为唯一表结构定义真源，按双库边界物理拆分两套版本化迁移目录：

```text
server/
├── atlas.hcl                          # Atlas 双环境配置（master / product）
├── data/
│   ├── default/
│   │   ├── ent/schema/*.go            # 主库模型真源（不变）
│   │   └── migrations/                # 主库版本化 SQL 目录（embed.FS 打包）
│   │       ├── 2026xxxx_baseline.sql
│   │       └── atlas.sum              # 迁移目录完整性校验和
│   └── product/
│       ├── ent/schema/*.go            # 产品子库模型真源（不变）
│       └── migrations/                # 产品子库版本化 SQL 目录（embed.FS 打包）
│           ├── 2026xxxx_baseline.sql
│           └── atlas.sum
└── cmd/migrate/main.go                # 统一受控迁移 CLI（支持 --scope / --product / --baseline）
```

### 2.2 迁移历史表设计

- **主库**与**每个产品子库**各自维护一张独立的迁移历史表 `atlas_schema_revisions`（由 Atlas 标准协议管理），记录：
  - `version`（迁移版本号，时间戳前缀）
  - `description`（变更描述）
  - `type`、`applied`、`total`（执行进度，用于识别中断/Dirty 状态）
  - `executed_at`、`execution_time`（执行时间与耗时审计）
  - `error`、`error_stmt`（失败语句定位）
  - `hash`（文件校验和，防篡改）
- **与现有主库字段的协同**：
  - 主库 `products.schema_version` 与 `products.last_migrated_at` 保留不变，作为管理后台展示与快速筛选的摘要字段；
  - 每次产品子库版本化迁移完成后，将 `products.schema_version` 同步更新为该库最新已应用的迁移版本号（替代手工维护的 `ProductSchemaVersion` 字符串常量）。

### 2.3 开发期生成 vs 生产期执行分离

1. **开发期（生成与审阅）**：
   - 修改 `ent/schema/*.go` 后，运行 `task migration:diff:master` 或 `task migration:diff:product`；
   - Atlas 通过本地临时 Dev PostgreSQL 实例（`dev` URL）自动比对 `ent://` Schema 与已有 `migrations/` 目录，生成增量 `.sql` 并更新 `atlas.sum`；
   - 开发者人工审阅生成的 `.sql`（大表索引改为 `CONCURRENTLY`、补齐 `lock_timeout`、数据变更拆为安全步骤），随业务代码一同提交 PR。
2. **生产期（纯 Go 受控执行，零外部 CLI 强依赖）**：
   - 两套 `migrations/` 目录通过 Go `//go:embed` 打入 `cmd/migrate` 与 `worker` 二进制；
   - 生产运维继续沿用现有入口 `cmd/migrate --scope=master|products|all --product=<key>` 及 Worker 建库流程 `Provisioner.Provision`；
   - 执行时按目标库 `atlas_schema_revisions` 增量应用未执行版本，支持非事务模式（`-- atlas:txmode none`）与单产品咨询锁互斥；
   - 同时也 100% 兼容运维/DBA 直接使用 `atlas migrate apply` 对指定库执行。

---

## 3. 阶段一（切换前）开发防呆约定

为确保全量开发完成后能“一键平滑切换”，当前开发期必须遵守以下约定：

1. **索引命名保持稳定**：新增复合索引或唯一索引时，优先通过 `.StorageKey("idx_...")` / `.StorageKey("uq_...")` 固定索引名，避免切换后因命名差异触发无意义的重建。
2. **严禁服务启动自动迁移**：`admin`、`api`、`worker` 启动时绝不调用 `Schema.Create`，保持所有迁移集中在 `cmd/migrate` 与 `Provisioner`。
3. **新增历史兼容逻辑标记清零**：开发期若迫不得已在 `premigrate.go` 新增存量列转换逻辑，须标明 `// TODO(DB-MIGRATION-ATLAS-001): 切换基线后移除`，切换时统一清空历史包袱。
4. **避免在 Schema 中使用易变表达式默认值**：新增非空列优先使用常量默认值（PG 11+ 元数据秒级加列，不重写表）。

---

## 4. 全量开发完成后“一键切换”操作手册（Checklist）

全量功能开发完成、准备进入稳定测试/生产上线前，按以下 5 步完成切换：

### Step 1：开启 Ent 版本化迁移特性
修改以下两处 `go:generate` 指令，追加 `--feature sql/versioned-migration`：
- [server/data/default/ent/generate.go](file:///e:/wwwroot/zhourenlier/new/server/data/default/ent/generate.go)：
  ```go
  //go:generate go run -mod=mod entgo.io/ent/cmd/ent generate --feature sql/versioned-migration ./schema
  ```
- [server/data/product/ent/generate.go](file:///e:/wwwroot/zhourenlier/new/server/data/product/ent/generate.go)：
  ```go
  //go:generate go run -mod=mod entgo.io/ent/cmd/ent generate --feature sql/upsert --feature sql/execquery --feature sql/versioned-migration ./schema
  ```
执行 `task ent:generate` 重新生成双库 Ent 代码。

### Step 2：新增 `server/atlas.hcl` 配置
在 `server/atlas.hcl` 中声明 `master` 与 `product` 两个环境（Dev DB URL 仅通过环境变量传入，严禁硬编码密钥）：
- `env "master"`：`src = "ent://data/default/ent/schema"`，`dir = "file://data/default/migrations"`
- `env "product"`：`src = "ent://data/product/ent/schema"`，`dir = "file://data/product/migrations"`
- 开启 `lint` 检查：拦截破坏性变更（`DS101` 删表/删列警告、`PG101` 非并发建索引提示等）。

### Step 3：生成双库基线快照（Baseline）并清理旧钩子
1. 分别对主库与产品子库生成基线迁移文件：
   - `server/data/default/migrations/<timestamp>_baseline.sql` + `atlas.sum`
   - `server/data/product/migrations/<timestamp>_baseline.sql` + `atlas.sum`
2. 审阅两份基线 SQL（确认所有表、主键、外键、索引、注释完整无误）。
3. 清理仅用于开发期存量转换的历史钩子代码（[server/data/default/premigrate.go](file:///e:/wwwroot/zhourenlier/new/server/data/default/premigrate.go) 与 [server/data/product/premigrate.go](file:///e:/wwwroot/zhourenlier/new/server/data/product/premigrate.go)）。

### Step 4：切换 Go 执行器与存量库基线打标
1. 改造以下两处迁移调用，从 `client.Schema.Create(ctx)` 切换为读取 `embed.FS` 版本化迁移目录并更新 `atlas_schema_revisions`：
   - 主库：[server/data/default/data.go](file:///e:/wwwroot/zhourenlier/new/server/data/default/data.go) 中的 `Data.Migrate`
   - 产品子库：[server/data/product/provisioner.go](file:///e:/wwwroot/zhourenlier/new/server/data/product/provisioner.go) 中的 `Provisioner.Provision`
2. `server/cmd/migrate/main.go` 新增 `--baseline=<version>` 参数：
   - **存量已有数据的库**（如测试/预发库）：首次切换时执行 `--baseline=<baseline_version>`，仅创建 `atlas_schema_revisions` 并打标基线已完成，不重跑建表语句；
   - **全新空库 & Worker 动态新建产品子库**：直接从基线顺序执行至最新版本，确保结构 100% 一致。

### Step 5：补齐 Taskfile 与 CI 自动门禁
1. 在 `Taskfile.yml` 新增任务：
   - `migration:diff:master` / `migration:diff:product`（从 Ent Schema 生成增量迁移 SQL）
   - `migration:hash`（重算 `atlas.sum`）
   - `migration:lint`（执行 Atlas SQL 静态安全检查）
2. 在 `server/tests/validation/` 新增校验脚本并接入 `task server:check`：
   - 校验双库 `migrations/atlas.sum` 完整性；
   - 校验修改 `ent/schema/*.go` 时必须同步生成对应的迁移文件（防 Schema 与迁移漂移）；
   - 校验新增迁移 SQL 中，对业务表执行 `CREATE INDEX` 未带 `CONCURRENTLY` 或未设置 `lock_timeout` 时给出明确告警/阻断。

---

## 5. 切换后的大表无锁 DDL 与加索引红线规范

切换至版本化迁移后，凡涉及**存量可能超 50 万行以上的核心表**（如 `users`、`user_sessions`、`user_operation_logs`、`source_event_logs`、`source_daily_stats`、`outbox_events`、`admin_operation_logs`），所有迁移 SQL 必须遵守以下红线：

### 5.1 统一锁超时防雪崩
- 所有在线 DDL 文件头部必须显式设置短锁超时，防止等待长查询引发连接池雪崩：
  ```sql
  SET lock_timeout = '3s';
  ```
- 抢锁超时后允许安全重试，严禁无超时无限等待。

### 5.2 大表加索引（必须非事务 + `CONCURRENTLY`）
- 在该迁移文件首行声明非事务执行，并放开会话执行超时：
  ```sql
  -- atlas:txmode none
  SET lock_timeout = '3s';
  SET statement_timeout = '0';

  CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_source_event_logs_user_created
    ON source_event_logs (user_id, created_at DESC);
  ```
- 若并发建索引中途失败，PostgreSQL 可能残留 `INVALID` 索引；重新执行前须先 `DROP INDEX CONCURRENTLY IF EXISTS <idx_name>;`。

### 5.3 大表加唯一约束与 `NOT NULL` 约束
- **唯一约束（两步无锁）**：
  1. 非事务执行 `CREATE UNIQUE INDEX CONCURRENTLY uq_xxx ON tbl (col);`
  2. 瞬时挂接约束：`ALTER TABLE tbl ADD CONSTRAINT uq_xxx UNIQUE USING INDEX uq_xxx;`
- **`NOT NULL` 约束（三步无锁，PG 12+）**：
  1. `ALTER TABLE tbl ADD CONSTRAINT chk_col_not_null CHECK (col IS NOT NULL) NOT VALID;`（毫秒级）
  2. `ALTER TABLE tbl VALIDATE CONSTRAINT chk_col_not_null;`（仅加 `SHARE UPDATE EXCLUSIVE` 锁，不阻塞读写）
  3. `ALTER TABLE tbl ALTER COLUMN col SET NOT NULL;` + `DROP CONSTRAINT chk_col_not_null;`（复用已校验约束，秒级完成）

### 5.4 大表改列类型 / 拆表 / 历史数据回填（Expand & Contract）
- 严禁在迁移 SQL 中对大表直接执行 `ALTER COLUMN TYPE` 或单事务全量 `INSERT ... SELECT` / `UPDATE`。
- 必须按 4 个独立发布窗口演进：
  1. **Expand**：新增目标列（允许 `NULL` 或常量默认值）或新建目标表；
  2. **双写发布**：业务代码同时写入新旧结构；
  3. **独立分批回填**：编写按主键游标分批（如每批 1000~5000 行 + 限速休眠）的回填脚本，控制 IOPS 与主从延迟；
  4. **切读 & Contract**：校验数据一致后切读新结构，最后在低峰期删除旧列/旧索引。

### 5.5 多产品子库灰度发布与维护窗口协同
- 生产迁移严禁直接无验证全量 `--scope=all`，应遵循：
  1. 先升级主库：`cmd/migrate --scope=master`；
  2. 再选小流量测试产品灰度：`cmd/migrate --scope=products --product=<canary_key>`；
  3. 验证通过后再分批/全量升级剩余产品子库。
- 针对确实需要停写的高危大表变更，可单独开启目标产品的**单产品维护通知（`maintenance_notices`）**，由网关拦截为 `503 SERVICE_MAINTENANCE` 且不断连其他产品，在零写入窗口内完成迁移后再关闭维护开关。

---

## 6. 异常处理与不可突破红线

1. **Dirty 状态处理**：若某版本迁移执行中途失败，`atlas_schema_revisions` 会记录失败状态与报错语句；排查修复（例如清理 `INVALID` 索引或调大锁等待窗口）后方可继续执行，严禁手动清空迁移历史表。
2. **超时隔离**：`Provisioner.Provision` 的上下文超时（当前默认 5 分钟）在大表非事务建索引场景下应支持按命令行参数（如 `--timeout=30m`）覆写，避免误杀长耗时 `CONCURRENTLY` 索引构建。
3. **既有安全红线不变**：
   - 严禁执行 `DROP DATABASE`；
   - 对 `last_migrated_at` 非空的产品子库，严禁在实例找不到库时自动建空库；
   - 建库高权限账号（`provision_source`）仅限 `cmd/migrate` 与 `Worker` 使用，用完即关不入业务连接池。
