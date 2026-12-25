# 主库 Atlas 迁移目录（`server/migrations/master`）

## 目录职责

存放主库（`<db_prefix>master`）的全部版本化 PostgreSQL DDL 迁移文件与 `atlas.sum` 校验和，覆盖平台管理（管理员、权限组、会话、权限、审计日志）、产品元数据、单产品维护通知、Outbox、平台幂等记录及第三方登录主体/账号池/产品映射表。

## 变更要求

- 严禁修改已提交并应用的历史迁移文件，所有字段与索引演进均须新增独立版本 SQL。
- 修改后执行 `task atlas:hash` 更新 `atlas.sum`。
