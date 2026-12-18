# 跨服务数据桥接层（`data/bridge`）

本目录封装 `data/default` 主库 Provider 向 `data/product`、`pkg/messaging` 等无状态基础设施窄接口的共享适配器，消除 `admin`、`api`、`worker` 三个服务间的重复适配代码。

## 暴露能力

- `OutboxStoreAdapter`：将主库 `OutboxEventProvider` 适配为 `pkg/messaging.FailedMessageStore`。
- `NewFallbackPublisher`：统一构造带主库 Outbox 兜底的 `messaging.Publisher`，当 RabbitMQ 启动暂不可用时自动降级落盘。
- `ProductMetaAdapter`：将主库 `ProductProvider` 适配为 `data/product.ProductMetaLookup`。
- `httpbridge` 子包：面向 HTTP 服务（`admin`、`api`）提供 `common.ProductLookup` 与 `common.MaintenanceLookup` 适配。

## 依赖边界与禁止事项

- 本包不得引入 `gin`、`net/http` 或 `services/common`，确保 `worker` 进程引用本包时零 HTTP 传递依赖。
- 仅通过 `data/default` 导出的 Provider 与 `IsNotFound` 辅助函数交互，禁止直接导入 `data/default/ent`。
