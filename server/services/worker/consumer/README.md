# Worker 通用消费引擎 (`server/services/worker/consumer`)

## 职责

- 仅承载通用消费内核：公用消费循环（`consumer.go`）、事件注册表（`registry.go`）及错误分类与重试/DLQ 语义（`errors.go`）。
- 所有具体业务事件处理器均收口在子包 `consumer/handlers/` 中，按「一个事件一个独立文件」组织，避免业务处理器与消费引擎混写。

## 依赖边界与禁止事项

- 只依赖 `pkg/messaging`、`pkg/logging`、`pkg/observability` 与窄持久化接口，禁止依赖 HTTP、Ent、`data/*` 或具体业务服务。
- 维护时同步更新 `server/tests/unit` 的消息顺序与失败矩阵，并保留现有日志、指标及确认语义。
