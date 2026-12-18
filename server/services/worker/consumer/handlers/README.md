# Worker 业务事件处理器

## 职责

按“单一业务单文件”承载全部 RabbitMQ 异步事件处理器，仅实现 `consumer.Handler` 接口并与消费引擎解耦：

- `product_provision.go`：平台建库任务处理器（`platform.product.provision_requested`）。
- `user_registered.go`：产品用户注册事件处理器（`product.user.registered`）。
- `source_event.go`：推广渠道闭环事件统计处理器（`product.source.event_reported`）。
- `product_errors.go`：产品域目标错误定义与永久/重试错误分类映射。

## 依赖边界与禁止事项

- 仅允许单向依赖 `services/worker/consumer`、`pkg/messaging`、`conf` 与标准库。
- 严禁依赖 `data/*`、`ent`、`net/http`、`gin` 或其他业务服务，所有持久化经窄接口注入。
