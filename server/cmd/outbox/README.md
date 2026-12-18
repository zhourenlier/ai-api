# 主库 Outbox 运维命令 (`server/cmd/outbox`)

## 职责

提供主库失败兜底 Outbox（`outbox_events`）的运维统计、死信重放与手动清理子命令：

- `stats`：按 `product_id` 与 `source` 分组查看 `pending`/`dead` 统计及最旧等待时间。
- `requeue`：将 `dead` 状态记录重置为 `pending` 重新交由 Worker Relay 补发。
- `purge`：复用 Worker 清理调度器加 PostgreSQL 咨询锁手动执行一次分批清理（仅删超期 `sent` 记录，保留 `pending` 与 `dead`）。

## 常用指令

```bash
# 查看全平台或指定产品的 Outbox 统计
go -C server run ./cmd/outbox stats --config deploy/configs/config.yaml
go -C server run ./cmd/outbox stats --product-id=1 --config deploy/configs/config.yaml

# 重放死信（支持按单条 ID、按产品 ID 或全部死信）
go -C server run ./cmd/outbox requeue --id=100 --config deploy/configs/config.yaml
go -C server run ./cmd/outbox requeue --product-id=1 --config deploy/configs/config.yaml
go -C server run ./cmd/outbox requeue --all-dead --config deploy/configs/config.yaml

# 手动执行一次超期已发送记录分批清理
go -C server run ./cmd/outbox purge --config deploy/configs/config.yaml
```

也可通过 Task 调用：`task outbox:stats`、`task outbox:requeue -- --all-dead`、`task outbox:purge`。
