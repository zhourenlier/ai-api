# 订单、优惠券、会员授权、会员积分与异步回调业务域（Server）

本业务域涵盖产品子库（Schema `20261230000001`）下的单套餐交易、优惠券全生命周期、会员版本双态授权、会员积分账本（2 位小数定点 + 20 Hash 分区 + 按年独立物理分表 + 独立队列幂等扣退 + 两阶段预冻结/结算/解冻）、支付宝/微信 APIv3 多渠道收单及统一支付/退款外部回调能力。完整规格见 [order-coupon-membership-payment.md](../../../../docs/features/order-coupon-membership-payment.md)、[member-points.md](../../../../docs/features/member-points.md)、[alipay-payment.md](../../../../docs/features/alipay-payment.md) 与 [wechat-payment.md](../../../../docs/features/wechat-payment.md)。

## 核心架构与安全守卫

1. **PostgreSQL 事务防 `25P02` 规范**：
   - `order_callbacks` 幂等建单采用 `ON CONFLICT (order_no, event_type, refund_no) DO NOTHING`；
   - Worker 履约与退款事务内严禁吞掉 SQL 错误，渠道购买转化同步记录 `source_event_logs` 实现 PV/UV 去重；
   - 回调回传 `orders.params` 增量合并必须在 `db.WithTx` 内持有 `SELECT ... FOR UPDATE` 行锁完成。
2. **并发锁与持久化序号防单号冲突**：
   - 领券/兑券采用 `Redis 用户级锁 + coupons 行锁 (FOR UPDATE)` 双重防线防止击穿 `per_user_limit` 与总库存；
   - 统一拉起支付使用 `Redis OrderPayLock`，切渠道/切形态时先 `ClosePay` 关闭旧单，再将 `temp_orders.pay_seq` 持久化递增并通过 `Gateway.ExternalOrderNo` 生成新单号（微信 `W{seq}` / 支付宝 `A{seq}`）；正式单持久化 `pay_mch_id` 与 `channel_out_trade_no` 快照。
3. **重复付款复制建单与唯一流水幂等**：
   - 正式单建有唯一部分索引 `(pay_channel, channel_trade_no) WHERE channel_trade_no <> ''`；同一订单被二次付款时，锁原单复制生成一笔新的独立正式订单（`duplicate_of_order_no` 指向原单、清空优惠券、正常履约与回调），由后台按需手动退款。
4. **两阶段退款、失败回滚与 7 天窗口对账**：
   - 第三方退款优先使用 `channel_trade_no`，缺失时兜底 `channel_out_trade_no`；异步回调或 Worker 对账确认永久失败（如微信 `CLOSED`/`ABNORMAL`）时自动原子回滚订单至已支付允许重退；
   - Worker `orderReconciler` 经 `ListProcessingBetween` 在 SQL 层施加 7 天时间窗口下界，且校验 `MarkRefunded` 影响行数保证严格幂等。
5. **Webhook SSRF、微信回调防重放与密钥脱敏**：
   - `pkg/webhook` 复用全局连接池、禁止 30x 跳转，并在非 `dev` 环境于 `DialContext` 拨号前拦截环回/私网/云元数据 IP；
   - 微信 APIv3 回调强制校验 `Wechatpay-Timestamp`（±5 分钟防重放）与解密后 `mchid`/`appid` 一致性；
   - `GET /admin/v1/product-settings/payment-callback` 仅返回脱敏掩码与 `hasSignSecret`，`PATCH` 留空或传掩码保留原密钥。
6. **滞留单履约与临时单手动补单**：
   - 提供 `POST /admin/v1/orders/:id/retry-fulfill` 与 `POST /admin/v1/temp-orders/:id/sync-pay`（按持久化 `pay_seq` 精确查单）。
7. **会员积分账本（`user_points` / `user_point_ops` / `user_point_logs_<YYYY>`）**：
   - 全程 `BIGINT *_centi`（`1 = 0.01` 积分）零浮点运算，支持 2 位小数；`user_points` 与 `user_coupons` 按 `user_id` 采用 PostgreSQL 原生 20 路 Hash 分区，`user_points` 以含分区键的部分唯一索引保证永久积分单行与活动积分单行，普通临时积分支持多批次；
   - `user_point_ops` 承担全表唯一幂等（`idempotency_key`）、在途防并发超扣与 `allocations` 拆桶快照；除异步队列 FEFO 扣减/回退/发放（`{prefix}.points.worker`，路由键 `points.<shared|dedicated>.<productKey>.operation.requested`，默认绑定 `points.shared.#`）外，还支持两阶段桶级预冻结/按实消耗结算/全额解冻（`frozen_centi`）、管理员同步核减（可选 `allowPartial`）、管理端滞留单检索与手工重推、用户注销同事务清零作废（并主动失效 `UserPointsSummary` 缓存）及订单退款临时桶失效跨桶永久分置换补偿；
   - `user_point_logs_<YYYY>` 为顶层按年独立物理分表（无分区父表），建库与每日 `log_partitions` 任务自动预建当年与明年物理表且永久保留，读路径复用进程内 `verifiedYearlyLogTables` 缓存并支持 C 端相邻双年表无缝分页；
   - Worker 定时任务覆盖每日 `point_expiration`（`FOR UPDATE SKIP LOCKED` 到期归零）、每周 `point_history`（180 天终态操作单与普通失效死批次分批物理清理）及每日双库 `processed_messages`（30 天消费幂等表清理）。
