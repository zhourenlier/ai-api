# 架构决策记录

目录中保存影响模块边界、数据模型、消息契约、部署和兼容策略的长期决策。文件名使用递增编号和 kebab-case；已接受的 ADR 不直接改写，而是由新 ADR 替代。

## ADR 索引

| 编号 | 文档 | 状态 | 核心主题 |
| --- | --- | --- | --- |
| `0001` | [0001-composition-and-async-messaging.md](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0001-composition-and-async-messaging.md) | Accepted | 分层组合、依赖注入与异步消息架构 |
| `0002` | [0002-database-per-product.md](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0002-database-per-product.md) | Accepted | 主库与按产品独立分库（PostgreSQL 双库模型） |
| `0003` | [0003-publish-fallback-outbox.md](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0003-publish-fallback-outbox.md) | Accepted | RabbitMQ 直连发布与主库失败兜底 Outbox |
| `0004` | [0004-analytics-uv-row-lock-and-timezone.md](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0004-analytics-uv-row-lock-and-timezone.md) | Accepted | 渠道事件 UV 行锁统计与统一时区口径 |
| `0005` | [0005-ent-atlas-versioned-migrations.md](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0005-ent-atlas-versioned-migrations.md) | Accepted | 数据库迁移演进至 Ent + Atlas 版本化 SQL 迁移 |
| `0006` | [0006-rate-limiting.md](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0006-rate-limiting.md) | Accepted | Redis 原子限流、本地有界降级与 HTTP `429` 响应契约 |
| `0007` | [0007-observability.md](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0007-observability.md) | Accepted | 可观测性体系（Prometheus 指标、OTel 追踪与企业微信告警） |
| `0008` | [0008-docker-image-build.md](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0008-docker-image-build.md) | Accepted | 应用容器镜像构建规范、外部托管基础设施与测试服打包脚本 |
