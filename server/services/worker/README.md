# RabbitMQ Worker 服务

Worker 是独立的 RabbitMQ 消费进程，不提供 HTTP 路由也不使用 Wire。启动时必须显式启用 MySQL、RabbitMQ 和 Worker 配置；Redis 不是其必需依赖。

允许放置：消费循环、重试、DLQ、幂等记录与进程入口。消费者通过 `consumer + message_id` 唯一约束去重，并在成功后 ACK。

禁止放置：Outbox 调度、业务 HTTP Handler 和数据库自动迁移。消息策略变更必须记录在 `docs/CHANGELOG.md`。


## ARCH-REF-001 维护说明

internal/worker 负责资源装配和生命周期；consumer 是本服务消费管线包，允许集中黑盒测试访问，禁止直接导入 Ent、Data、HTTP 或其他业务服务。持久化用窄接口注入；不增加测试代理或第二套消费实现。
