# Worker 公共串行定时清理服务 (`server/services/worker/purge`)

## 职责

- 按配置的每周时间点（默认周一 03:00）通过 PostgreSQL 咨询锁互斥调度，统一按注册顺序**串行**执行所有 `Task` 清理任务：
  - `scheduler.go`：公共串行调度器、`Task` 接口、咨询锁互斥与下次执行时间计算；
  - `outbox_task.go`：内置主库 `outbox_events` 超过保留期 `sent` 记录的分批清理任务（严格保留 `pending` 与 `dead`）；
  - 其余业务清理任务（如产品库 3 个月渠道统计与日志清理）通过 `AddTask` 注册后在同一咨询锁下串行执行。

## 依赖边界与禁止事项

- 仅通过窄接口 `Store` 与 `Task` 操作数据库，禁止直接依赖 Ent 或 `data/*`。
- 所有清理任务必须分批删除并附带批间间隔，严禁单条无界 `DELETE` 锁表。
