# 产品子库 Schema 目录 (`server/data/product/ent/schema`)

## 职责

定义所有产品独立数据库共享的一致表结构（包含 `users`、`settings`、`user_sessions`、`user_operation_logs`、`sources`、`source_event_logs`、`source_daily_stats` 与 `processed_messages`）。

## 约束

- 产品子库结构变更遵循增量兼容原则（只加不删），以便 `Provisioner` 与 `cmd/migrate --scope=products` 安全升级全部产品库。
- 严禁在产品子库存放平台管理表、产品元数据或主库 Outbox 表。
