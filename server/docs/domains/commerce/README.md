# 订单、优惠券、会员授权与异步回调业务域（Server）

本业务域涵盖产品子库（Schema `20261225000003`）下的单套餐交易、优惠券全生命周期、会员版本双态授权及统一支付/退款外部回调能力。完整规格见 [order-coupon-membership-payment.md](../../../../docs/features/order-coupon-membership-payment.md)。

## 核心架构与安全守卫

1. **PostgreSQL 事务防 `25P02` 规范**：
   - `order_callbacks` 幂等建单采用 `ON CONFLICT (order_no, event_type, refund_no) DO NOTHING`；
   - Worker 履约与退款事务内严禁吞掉 SQL 错误，渠道购买转化同步记录 `source_event_logs` 实现 PV/UV 去重；
   - 回调回传 `orders.params` 增量合并必须在 `db.WithTx` 内持有 `SELECT ... FOR UPDATE` 行锁完成。
2. **并发锁保护**：
   - 领券/兑券采用 `Redis 用户级锁 + coupons 行锁 (FOR UPDATE)` 双重防线防止击穿 `per_user_limit` 与总库存；
   - 免付转正使用 `Redis OrderPayLock + temp_orders 行锁` 防并发重复转正。
3. **Webhook SSRF 与密钥脱敏**：
   - `pkg/webhook` 复用全局连接池、禁止 30x 跳转，并在非 `dev` 环境于 `DialContext` 拨号前拦截环回/私网/云元数据 IP；
   - `GET /admin/v1/product-settings/payment-callback` 仅返回脱敏掩码与 `hasSignSecret`，`PATCH` 留空或传掩码保留原密钥。
4. **滞留单履约补偿**：
   - 提供 `POST /admin/v1/orders/:id/retry-fulfill` 供管理员对极端崩溃滞留的 `fulfill_status=1/4` 正式单重新投递 `product.order.paid`。
