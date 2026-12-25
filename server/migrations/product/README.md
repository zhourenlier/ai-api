# 产品子库 Atlas 迁移目录（`server/migrations/product`）

## 目录职责

存放所有产品子库（`<db_prefix><product_key>`）共享的公共表版本化 PostgreSQL DDL 迁移文件与 `atlas.sum` 校验和。

## 分区表说明

- `source_event_logs` 与 `user_operation_logs` 采用 PostgreSQL 声明式按月范围分区（`PARTITION BY RANGE (created_at)`），复合主键为 `(id, created_at)`，并自带 `_default` 兜底分区防止跨月边界写入失败。
- 当月及未来 3 个月子分区由 `Provisioner`（建库/迁移时）与 Worker 定时任务 `log_partitions` 自动幂等预建。
- `source_event_logs` 超过保留期的整月历史分区由 Worker `source_analytics` 任务通过 `DETACH PARTITION CONCURRENTLY + DROP TABLE` 自动释放；`user_operation_logs` 含注销备份审计证据，默认永久保留不自动删除。
