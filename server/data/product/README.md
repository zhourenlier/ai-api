# 产品子库数据层 (`server/data/product`)

## 职责

封装所有产品独立数据库（`<db_prefix><product_key>`，默认 `project_<product_key>`）的共享数据访问、按整数 `productId` 复用的多库连接池管理、受控建库与公共表结构迁移以及启动期库位置自检。

## 文件划分

- `data.go`：单产品库 `ProductData`、`ProductSchemaVersion` 与事务封装 `WithTx`。
- `user.go`：产品子库 `users` 表级 Provider。
- `processed_message.go`：产品子库 `processed_messages` 幂等表级 Provider。
- `manager.go`：`ProductDBManager` 多库连接池懒加载、复用、`singleflight` 防击穿、LRU 淘汰与主动驱逐。
- `provisioner.go`：受控建库（`pg_database` 检查 + `CREATE DATABASE "<db>" ENCODING 'UTF8'`）与公共表结构迁移，含防误改建空库保护与 PostgreSQL 会话级咨询锁（`pg_try_advisory_lock`）。
- `inspector.go`：进程启动时按 PostgreSQL 实例分组查询 `pg_database` 自检已建库产品库位置。

## 更新产品子库数据结构操作指引

1. 在 `ent/schema/` 下新增或修改表定义（新增列建议带默认值或可空，保证向后兼容）。
2. 重新生成产品子库 Ent 代码并递增 `data.go` 中的 `ProductSchemaVersion`：
   ```bash
   task ent:generate:product
   # 或 go -C server generate ./data/product/ent
   ```
3. 先灰度迁移单个产品子库，再全量升级全部已就绪产品子库：
   ```bash
   go -C server run ./cmd/migrate --config deploy/configs/config.yaml --scope=products --product=test
   go -C server run ./cmd/migrate --config deploy/configs/config.yaml --scope=products
   ```
   > Ent `Schema.Create` 仅执行安全增量变更（建表、加列、加索引）；删列、改类型等破坏性变更须经评审后采用兼容过渡方案或受控 SQL 执行。

## 依赖边界与禁止事项

- 仅依赖 `conf`、`pkg/observability` 与本目录 `ent/`；通过窄接口读取主库产品元数据，不反向依赖业务服务或 HTTP 层。
- 严禁执行 `DROP DATABASE`；严禁对已建库成功过的产品（`last_migrated_at` 非空）在新实例自动建空库；`provision_source` 高权限连接严禁进入连接池缓存。
