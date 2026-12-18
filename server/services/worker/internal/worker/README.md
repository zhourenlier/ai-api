# Worker 应用装配层 (`server/services/worker/internal/worker`)

## 职责

装配配置、主库/产品子库数据层、Redis 锁、RabbitMQ 消费者、`consumer/handlers` 业务处理器、Outbox 补发器（`relay`）与公共串行清理调度器（`purge`），并统一管理优雅关闭。

## 文件布局（单一文件职责）

- `application.go`：Worker 进程装配、队列启动与优雅关闭；
- `adapter_product_db.go`：产品子库连接解析与错误映射；
- `adapter_provision.go`：产品建库状态与 `Provisioner` 适配器；
- `adapter_user_event.go`：产品用户注册事件持久化适配器；
- `adapter_source_event.go`：推广渠道事件持久化适配器（含 Redis 并发 UV 锁）；
- `adapter_outbox.go`：主库 Outbox 补发与清理适配器；
- `purge_tasks.go`：产品库 3 个月历史数据串行清理任务实现。

## 依赖边界与禁止事项

- 允许放置：应用工厂、窄接口适配器、生命周期管理与清理任务装配。
- 禁止放置：Wire 组合根、HTTP Handler、跨业务巨石适配器文件。维护时同步更新测试与 `docs/CHANGELOG.md`。
