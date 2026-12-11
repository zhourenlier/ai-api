# Ent 模型定义

每个业务实体使用独立 Go schema 文件。本目录是 Ent 模型唯一允许手工编辑的位置；修改后执行 Ent 生成、迁移测试，并将数据变更和回滚记录到 `docs/CHANGELOG.md`。

允许放置：MySQL 实体字段、索引和关系定义。禁止放置：生成代码、业务 Repository 和迁移执行逻辑。
