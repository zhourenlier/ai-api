# 主库 Outbox 补发模块 (`server/services/worker/relay`)

## 职责

仅扫描主库唯一 `outbox_events` 表，使用 `FOR UPDATE SKIP LOCKED` 领取待发送记录并原样重发至 RabbitMQ；支持多 Worker 并发安全、指数退避重试与超上限标记 `dead`。

## 依赖边界与禁止事项

- 持久化与底层发布均经窄接口 `Store`、`RawPublisher` 注入，禁止直接依赖 Ent 或 `data/default`。
- 补发失败只更新原记录状态，严禁再次写入新的 Outbox 记录。
