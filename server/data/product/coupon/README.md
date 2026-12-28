# 产品子库优惠券数据访问层（`data/product/coupon`）

## 职责说明

封装单个产品子库中优惠券域三张表的数据持久化与并发原子计数能力：
- `coupons`（优惠券模板、库存原子扣减与领取/已用人数统计）；
- `user_coupons`（用户持券实例、下单绑定占用、支付核销、正式单退款原路退回与未付单 3 天清理失效）；
- `coupon_usages`（优惠券核销与原路退回审计记录）。

## 依赖边界与禁止事项

- 仅依赖 `data/product/ent`、`server/model` 与 Go 标准库，禁止反向导入 `data/product`、`services/*` 或 HTTP 框架。
- 业务规则校验与编排由上层 `biz` / `repository` 完成，本包只提供单表与事务内原子 SQL 能力。
