# 支付与退款通道策略层（`pkg/paygateway`）

提供厂商与通道无关的统一支付/退款策略接口（`Gateway`）及通道注册路由器（`Registry`），用于将订单状态机与具体支付通道（优惠券/0元免付、微信支付、支付宝、Apple IAP 等）彻底解耦。

## 暴露能力
- `Gateway`：统一定义 `Channel()`、`InitiatePay()`、`VerifyPayNotify()`、`InitiateRefund()`、`VerifyRefundNotify()`；
- `Registry`：按整数支付通道枚举（`sharedmodel.PayChannel*`）路由到对应策略实现；
- `CouponFreeGateway`：内置的 `PayChannelCoupon` 同步免付及原路退券通道实现，由 `DefaultRegistry()` 默认注册。

## 依赖边界
- 仅依赖 Go 标准库与 `project.com/model`，严禁依赖 `data/*`、`ent` 或任何业务服务。
