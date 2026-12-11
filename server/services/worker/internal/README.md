# Worker 内部实现

存放 RabbitMQ 消费和业务消息处理。消息处理必须幂等，并在业务处理成功后确认消费。

允许放置：消费流程、重试、DLQ 与消息处理器。禁止放置：HTTP 路由、数据库迁移和可靠投递调度器。变更时更新本目录 README 与 `docs/CHANGELOG.md`。
