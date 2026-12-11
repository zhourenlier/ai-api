# ADR 0001：Wire 组合根与直连 RabbitMQ

## 状态

Accepted

## 决策

api 和 admin 分别使用 Google Wire 生成组合根与 cleanup 链；Worker 保持普通工厂。关系数据库统一为 MySQL 8.0。业务事务提交后，Biz 可直接调用 RabbitMQ publisher，并等待 deferred publisher confirm；Worker 按事件类型分发，只有 Handler 成功后才写 `ProcessedMessage` 的 `consumer + message_id` 幂等记录并 ACK，失败走确认式重试队列或持久化 DLQ。

## 影响

不保留 `OutboxEvent`、调度器、租约或行锁。外部运维环境负责提供 MySQL 和 RabbitMQ；仓库不包含基础设施构建文件。消息发布失败记录结构化错误与指标，但不会回滚已提交的业务事务。处理器负责按 `message_id` 使自身副作用幂等。

## 风险与替代方案

直接发布无法原子地同时提交数据库和消息，发布确认失败可能造成异步事件缺失。若业务要求可靠投递，必须在新 ADR 中批准后恢复 Outbox 或接入其他可靠投递方案；不得在业务代码中静默补回。
