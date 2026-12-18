# ADR 0001：Wire 组合根与直连 RabbitMQ

## 状态

Superseded（部分被 ADR 0002 / ADR 0003 及 PostgreSQL 切换替代；Wire 组合根与消费后幂等原则继续有效）

> 修订说明：关系数据库已由 MySQL 8.0 统一演进为 PostgreSQL（见 ADR 0002 与 `OPS_DEVELOPMENT_RULES.md`）；消息发布失败兜底与双队列直达重试拓扑已由 ADR 0003 修订并落地。以下保留原始决策记录以供追溯。

## 决策

api 和 admin 分别使用 Google Wire 生成组合根与 cleanup 链；Worker 保持普通工厂。关系数据库统一为 MySQL 8.0。业务事务提交后，Biz 可直接调用 RabbitMQ publisher，并等待 deferred publisher confirm；Worker 按事件类型分发，只有 Handler 成功后才写 `ProcessedMessage` 的 `consumer + message_id` 幂等记录并 ACK，失败走确认式重试队列或持久化 DLQ。

## 影响

不保留 `OutboxEvent`、调度器、租约或行锁。外部运维环境负责提供 MySQL 和 RabbitMQ；仓库不包含基础设施构建文件。消息发布失败记录结构化错误与指标，但不会回滚已提交的业务事务。处理器负责按 `message_id` 使自身副作用幂等。

## 风险与替代方案

直接发布无法原子地同时提交数据库和消息，发布确认失败可能造成异步事件缺失。若业务要求可靠投递，必须在新 ADR 中批准后恢复 Outbox 或接入其他可靠投递方案；不得在业务代码中静默补回。
