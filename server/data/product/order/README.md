# 产品子库订单、归因、退款与回调数据访问层（`data/product/order`）

## 职责说明

封装单个产品子库中交易订单域五张表的数据持久化能力：
- `temp_orders`（未支付临时订单表：支持一单一套餐、改价标记与 3 天过期批删）；
- `orders`（已支付正式订单主表：业务自包含、支持 `params` 动态扩展增量合并）；
- `order_extras`（正式订单 1:1 专属归因环境 `source_id` 与三方支付原始报文表，零未付孤儿数据）；
- `order_refunds`（订单退款单表，唯一索引防重复退款）；
- `order_callbacks`（订单支付/退款外部异步 HTTP 回调通知任务表，维护状态、失败次数与重试计划）。

## 依赖边界与禁止事项

- 仅依赖 `data/product/ent`、`server/model` 与 Go 标准库，禁止反向导入 `data/product`、`services/*` 或 HTTP 框架。
