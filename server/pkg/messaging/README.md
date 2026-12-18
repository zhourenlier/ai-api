# 消息队列基础设施 (`server/pkg/messaging`)

## 职责

封装 RabbitMQ 连接生命周期、双共用队列直达拓扑声明、路由键生成、统一发布入口（含失败自动转主库 Outbox）与按队列消费能力。

## 文件划分

- `event.go`：统一事件信封 `Event`、平台/产品事件类型常量与载荷结构。
- `routing.go`：交换机、队列、专属重试/死信队列命名规范与 `shared`/`dedicated` 路由键生成。
- `topology.go`：`platform` / `product` 双共用队列及默认交换机直达 `.retry`/`.dead` 拓扑声明。
- `headers.go`：AMQP Header 拷贝、重试计数读取与 JSON 编解码。
- `transport.go`：RabbitMQ 底层通道管理与确认发布实现。
- `client.go`：面向底层发送、重试与消费的客户端封装。
- `publisher.go`：业务与消费侧唯一发布入口 `Publisher`，发送或重试失败时通过窄接口 `FailedMessageStore` 写入主库 Outbox。
- `provider.go`：Wire ProviderSet 聚合。

## 依赖边界与禁止事项

- 仅依赖 `conf`、`pkg/observability` 与 `amqp091-go`，严禁依赖业务服务、数据层或 Ent。
- 业务代码必须统一经 `Publisher` 发布消息，禁止绕过直连底层 `Transport`。
