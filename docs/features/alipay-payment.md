# 支付宝配置化接入、统一公共收银台与 `common` 服务架构规格（`PAYMENT-ALIPAY-COMMON-001`）

> **状态**：已确认并落地  
> **关联文档**：[order-coupon-membership-payment.md](file:///e:/wwwroot/zhourenlier/new/docs/features/order-coupon-membership-payment.md)、[00_project_map.md](file:///e:/wwwroot/zhourenlier/new/docs/00_project_map.md)

## 1. 已确认核心业务与架构决策

1. **后端 `common` 架构治理（对标 `api`）**：
   - 原 `server/services/common` 中的跨服务 HTTP 中间件与 `batch/` 执行器下沉归位至 `server/pkg/httpmw/`（零业务与数据依赖）。
   - `server/services/common` 重建为第 4 个独立常驻 HTTP 服务（默认 `:8002`，对应 `url_vars.common_url`），严格遵循 `cmd/server → internal/server → api/router → api/v1 → internal/biz → internal/repository → data/pkg` 单向分层与 Wire 装配。
   - **单一职责红线**：`services/common` 仅承载跨产品轻量公共支付页（Go `embed.FS` 模板直出 `GET /pay/:product_key/:order_no`）与第三方异步 Webhook 回调网关（`POST /webhooks/:provider/notify/:account_code`、`POST /webhooks/:provider/refund-notify/:account_code`）；**一切订单摘要查询、拉起支付、0 元券确认、状态同步等业务数据请求全部统一走 `services/api`（`:8000`）**。
2. **三级支付渠道配置化（兼容后续微信支付）**：
   - **平台级（主库 `payment_accounts`）**：统一存储支付宝（`provider=3`）与预留微信支付（`provider=2`）账号，同时提供 `mch_id` 与 `app_id` 列及 JSONB 多端 `app_ids` 槽位；敏感私钥/证书经 AES-256-GCM 密文落库，接口绝不回显明文；变更或停用时级联失效 Redis 账号缓存。
   - **产品级（产品库 `settings.payment_channels`）**：按产品配置支付宝/微信启用开关、默认收单账号 `code`、回调地址模板（`{common_url}/webhooks/alipay/notify/{account_code}`）与收银台地址模板（`{common_url}/pay/{product_key}/{order_no}`）。
   - **套餐级（`plans.payment_config.{alipay_mch_id, wechat_mch_id}`）**：可按账号 `code` 单独覆盖产品默认账号，留空自动回退。
3. **交易全形态、3 天重复拉起与资金安全护栏**：
   - 支持支付宝普通公钥模式 + 公钥证书模式 + 沙箱开关，支持 `page`/`wap`/`app`/`qr` 4 种形态；业务拉起接口统一收口为 `POST /api/v1/orders/pay/initiate`（保留 `/orders/pay/coupon` 兼容），并预留 `oauthCode` 适配后续微信内 JSAPI。
   - 3 天有效期重复拉起：`time_expire = temp_orders.expire_at - 5m`，最后 5 分钟禁止拉起；`temp_orders` 记录 `pay_account_id`、`last_pay_channel`、`last_trade_type`，切换渠道/账号/形态重拉时自动调旧渠道 `ClosePay`；`orders` 与 `order_refunds` 永久固化 `pay_account_id`。
   - **跨渠道重复付款保护**：回调/查单命中已存在正式单时，必须比对 `pay_channel` 与 `channel_trade_no`；一致才幂等放行，不一致判定为跨渠道重复付款，记录最高级别资金 `ERROR` 告警并自动触发第二笔多付款项原路全额退回。
   - **公共支付页兼容微信 H5/WebView**：页面显式设置 `<meta name="referrer" content="origin">`，支持 `&returning=1` 回跳主动查单，微信内点支付宝给出右上角浏览器打开引导蒙层，PC 扫码轮询仅在页面可见时阶梯执行。
