# Worker 应用装配层 (`server/services/worker/internal/worker`)

## 职责

装配配置、主库/产品子库数据层、Redis 锁、RabbitMQ 消费者、`consumer/handlers` 业务处理器、Outbox 补发器（`relay`）与公共串行清理调度器（`purge`），并统一管理优雅关闭。

## 文件布局（单一文件职责）

- `application.go`：Worker 进程装配、队列启动与优雅关闭；
- `product_runner.go`：就绪产品子库串行遍历（`forEachReadyProductDB`）与分批休眠循环（`runBatchLoop`）公共执行器；
- `adapter_product_db.go`：产品子库连接解析与错误映射（`resolveReadyProductTarget` / `resolveReadyProductDB`）；
- `adapter_provision.go`：产品建库状态与 `Provisioner` 适配器；
- `adapter_user_event.go`：产品用户注册事件持久化适配器；
- `adapter_source_event.go`：推广渠道事件持久化适配器（含 Redis 并发 UV 锁）；
- `adapter_outbox.go`：主库 Outbox 补发与清理适配器；
- `adapter_order.go`：订单支付履约（含会员与积分双桶发放）、退款回收与外部回调适配器；
- `adapter_point.go`：积分异步操作队列消费适配器与运行指标埋点；
- `purge_tasks.go`：产品库按月历史数据与会话清理任务实现；
- `purge_point_history.go`：超 24 小时僵尸预冻结自动解冻与 180 天终态积分操作单/死批次物理清理任务；
- `purge_processed_messages.go`：主库与产品库消费幂等表 30 天保留期分批清理任务。

## 依赖边界与禁止事项

- 允许放置：应用工厂、窄接口适配器、生命周期管理与清理任务装配。
- 禁止放置：Wire 组合根、HTTP Handler、跨业务巨石适配器文件。维护时同步更新测试与 `docs/CHANGELOG.md`。
