# ADR 0003：失败兜底主库 Outbox、每周清理与双队列消息拓扑

## 状态

Accepted（补充并修订 ADR 0001 的消息发布失败处理与 RabbitMQ 拓扑部分）

## 背景

ADR 0001 采用“事务提交后直连发布 RabbitMQ、不保留 Outbox”与“单队列 + 重试队列回投总交换机”的极简方案。在引入多产品分库与异步建库后，存在两个结构性问题：

1. 建库等慢任务与高频产品业务混在单队列会导致队头阻塞；且扩展为多队列后，原重试队列到期回投 `project.events` 会导致消息被重复广播到其他无关队列。
2. 当 RabbitMQ 短暂抖动或重启时，直连发布失败或消费者投递重试队列失败仅靠日志无法自动恢复。

同时，若采用“每库一张事务内 Outbox”，Worker 需循环轮询所有产品子库，运维与空扫描成本高。

## 决策

1. **保留“事务提交后直连发布”，新增“主库唯一失败兜底 Outbox”**：
   - 所有业务发布与消费者重试投递统一经 `messaging.Publisher` 执行；正常情况下直连 RabbitMQ 并等待 publisher confirm，零额外数据库写入。
   - **仅在 RabbitMQ 发布失败或消费者投入重试队列失败时**，由 `messaging.Publisher` 自动写入主库唯一一张 `outbox_events` 表（以整数 `product_id` 关联产品，平台消息为 `NULL`，不扫描产品子库）。
   - 若写入 Outbox 也失败（主库同时不可用）：业务侧记录 `OUTBOX_WRITE_FAILED` 告警指标且不回滚已提交事务；消费侧不 ACK，将原消息退回队列不丢失。
   - **明确接受的边界风险**：业务事务提交后、发消息前进程崩溃导致的消息丢失不在本期覆盖范围内；建库消息丢失时可在后台对 `pending` 超过 5 分钟的产品手动重新触发建库。
2. **Worker 内置补发与每周定时清理**：
   - `Relay`（位于 `services/worker/relay`）：仅扫描主库 `outbox_events`，使用两阶段短事务与 `FOR UPDATE SKIP LOCKED` 领取 `pending` 记录并写入按批次大小计算的微秒对齐动态租约（最少 60 秒、每条 2 秒、上限 5 分钟），事务提交释放行锁后再原样发布；发送前检查剩余租约不足 15 秒则提前中止本批剩余记录，回写状态时以 `status = 'pending' AND next_retry_at = $leaseUntil` 做 CAS 归属校验防止并发覆盖；成功标 `sent`，失败指数退避，超过 `max_attempts`（默认 20）标记 `dead` 并告警。
   - `PurgeScheduler`（位于 `services/worker/purge`）：按配置（默认每周一 03:00）通过 PostgreSQL 会话级咨询锁 `pg_try_advisory_lock(hashtext('outbox_purge'))` 互斥执行，按每批 1000 条循环删除 `sent_at` 超过保留期（默认 7 天）的 `sent` 记录，保留 `pending` 与 `dead`。配套提供 `server/cmd/outbox`（`stats` / `requeue` / `purge`）。
3. **双共用队列与独立直达重试/死信拓扑**：
   - 单一 topic 交换机 `{prefix}.events`（`rabbitmq.prefix` 改为 `project`，以 `.` 分隔）。
   - 划分为两个共用工作队列，不按产品建队列：
     - `{prefix}.platform.worker`（绑定 `platform.#`，QoS 1，重试 TTL 60s，最大尝试 10 次）：承载建库、迁移等慢任务。
     - `{prefix}.product.worker`（绑定 `product.shared.#`，QoS 10，重试 TTL 30s，最大尝试 5 次）：承载所有产品日常业务消息。
   - **修正重试二次广播**：每个工作队列拥有独立 `.retry` 和 `.dead` 队列，均通过默认交换机 `""` 按队列名直达（`.retry` 到期只回到原工作队列，工作队列拒收只进入自己的 `.dead`）。
   - **路由键与未来拆队列预留**：平台路由键 `platform.<实体>.<动作>`；产品路由键默认 `product.shared.<product_key>.<实体>.<动作>`，`Event.Type` 不含产品标识，消息体与 AMQP Header 携带整数 `productId` / `x-product-id`。未来单产品流量暴增时，新建 `{prefix}.product.<key>.worker` 绑定 `product.dedicated.<key>.#` 并将主库 `products.queue_mode` 切为 `dedicated`，原共用队列无需修改绑定且不会再收到该产品新消息。
4. **消费幂等同库事务提交**：
   - 平台消息写入主库 `processed_messages`；产品消息由消费者按 `productId` 经 `ProductDBManager` 连接对应产品库，在同一产品库事务内完成业务处理与 `processed_messages` 幂等写入后 ACK。

## 影响

- 修订 `AGENTS.md`、`OPS_DEVELOPMENT_RULES.md` 与 `server/tests/validation/check-postgres-architecture.mjs`（放行 `outbox_event.go` / `OutboxEvent`，继续禁止旧 `Dispatcher` 命名与 MySQL 驱动）。
- `pkg/messaging` 仅定义 `FailedMessageStore` 窄接口，保持 `pkg` 零业务与零 Ent 依赖。
- 运维在确认旧队列 `project_worker` / `project_retry` 消费完毕后，手动清理旧队列及 `project.events.dlx`。

## 风险与回滚

- **风险**：补发或崩溃窗口可能产生重复投递，依赖消费者同库事务中的 `processed_messages` 严格去重。
- **回滚**：回滚代码即可；主库 `outbox_events` 保留不删，未发送记录在恢复上线后可继续补发。
