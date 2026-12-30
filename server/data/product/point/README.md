# 产品子库会员积分数据访问子包 (`server/data/product/point`)

## 职责

封装单个产品子库中 `user_points`（按 `user_id` 20 路 Hash 分区：永久唯一单行 + 活动唯一单行 + 普通临时多批次）、`user_point_ops`（`idempotency_key` 全表唯一操作凭证与 `0.01` 粒度 `allocations` 拆桶快照）与 `user_point_logs_<YYYY>`（顶层按年独立物理分表，无分区父表）的全部数据访问与核心事务账本引擎：

- `bucket.go` / `op.go` / `log.go` / `yearly_table.go`：批次读写、汇总、操作单幂等受理与滞留查询、按年独立物理表自动预建与进程内表存在性缓存；
- `direct.go` / `engine.go` / `order_refund.go`：同步发放、队列异步 FEFO 扣减/原路回退/发放、订单退款回退与临时桶失效跨桶永久分置换补偿；
- `freeze.go`：两阶段桶级预冻结、按实消耗结算与取消解冻（`frozen_centi`）；
- `admin_deduct.go` / `user_cancel.go`：管理员手动核减（含 `allowPartial`）与用户注销同事务余额/冻结/待扣清零作废；
- `log_cross_year.go` / `purge.go`：C 端相邻双年表无缝分段分页与 180 天终态操作单/普通失效死批次分批物理清理。

## 依赖边界与禁止事项

- 仅依赖 `data/product/ent`、`server/model` 与 Go 标准库；禁止依赖上层 `services/*` 或 Redis/RabbitMQ。
- 所有余额与流水数量均采用 `int64` `centi` 定点整数（`100 = 1` 积分，`1 = 0.01` 积分），严禁使用 `float64`。
- 同事务内操作多条积分批次前必须先锁定用户行锚点，防止并发多桶加锁死锁。
