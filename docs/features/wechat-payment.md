# 微信支付（APIv3）全链路接入功能规格文档

> 需求编号：`PAYMENT-WECHAT-V3-001`  
> 状态：已确认并落地（零数据库表结构迁移，100% 复用既有全局支付账号池与 `common` 公共网关架构）

---

## 1. 业务目标与已确认决策

1. **零 DDL 复用三级支付配置**：
   - 全局平台级：复用主库 `payment_accounts`（`provider = 2`），密钥与证书统一经 AES-256-GCM 加密写入 `config` JSONB，脱敏回显 `has*` 布尔标记并配置 5 分钟 Redis 共享缓存与写后级联失效。
   - 产品级：复用产品子库 `settings.payment_channels.wechat`（开关、默认微信账号 `code`、回调模板 `{common_url}/webhooks/wechat/notify/{account_code}`）。
   - 套餐级：复用 `plans.payment_config.wechat_mch_id`（优先覆盖产品默认微信账号）。
2. **五端支付形态全覆盖**：
   - `jsapi`（微信内置浏览器 / 公众号网页支付，公共收银台自动无感静默授权换 `openid` 后通过 `WeixinJSBridge` 拉起原生支付）；
   - `h5`（手机外部浏览器 H5 支付，返回 `h5_url` 并自动拼接 `&redirect_url=` 回跳收银台核查）；
   - `miniapp`（微信小程序支付，使用 `wechat_app_ids.miniapp` 返回 `wx.requestPayment` 二次签名参数）；
   - `app`（原生移动 App 支付，使用 `wechat_app_ids.app` 返回 OpenSDK `clientParams` 二次签名参数）；
   - `qr`（微信 Native 扫码支付，仅 `api` 返回原始 `code_url` 字符串，二维码绘制职责完全归属子系统前端）。
3. **双验签模式无缝兼容新老微信商户**：
   - `sign_mode = 1`（**微信支付公钥模式，新商户推荐**）：配置 `wechat_public_key_id`（`PUB_KEY_ID_...`）+ 微信支付公钥 PEM，静态极速验签；
   - `sign_mode = 2`（**微信平台证书模式，老商户兼容**）：支持手动配置平台证书 PEM 兜底，留空时运行时自动调用 `/v3/certificates` 拉取并解密缓存（6 小时 TTL、128 上限有界缓存，零后台泄漏协程）。
4. **JSAPI / 小程序 `AppSecret` 智能双源获取**：
   - 微信支付账号支持可选填 `wechatMpSecret` / `wechatMiniAppSecret`；
   - **留空时自动按对应 `AppID` 回退复用主库 `oauth_apps`（第三方登录应用池）中已配置的密钥**；
   - 若请求方已登录且在产品子库 `user_oauth_bindings` 中已有同 `AppID` 的绑定 `openid`，未传 `oauthCode` 时优先直接复用。

---

## 2. 核心防坑与安全边界

1. **免登录公共收银台无感换 `openid`（防开放重定向）**：
   - `GET /api/v1/orders/checkout` 在微信渠道可用时签发 10 分钟有效期的 HMAC-SHA256 `state`，返回 `wechatMpAppId` 与 `wechatOauthUrl`（`scope=snsapi_base`）。
   - `services/common` 的 `GET /oauth/wechat/callback` 验签 `state` 后严格 `302` 仅跳回本服务相对路径 `/pay/:product_key/:order_no?token=...&wx_code=...&auto_pay=wechat`。
2. **微信退款回调禁带 `?` 查询串的路由级 O(1) 解法**：
   - 微信 APIv3 严禁 `notify_url` 携带 `?` 查询参数且退款报文无 `attach` 字段；
   - `services/common` 注册 `POST /webhooks/:provider/refund-notify/:account_code/:product_id`，Admin 发起微信退款时自动拼入整数 `:product_id` 路径段，实现零查询串 O(1) 定位产品子库。
3. **3 天内跨形态/跨渠道重复拉起防 `OUT_TRADE_NO_USED` / `ACQ.TRADE_HAS_CLOSE`（序号持久化落库）**：
   - `temp_orders.pay_seq`（`smallint DEFAULT 0`，产品子库迁移 `20261228000002`）持久化记录同一临时单的切端重拉序号；
   - 切换支付渠道、账号或端形态时，先调用旧渠道 `ClosePay` 关闭旧单，再将 `pay_seq` 递增写入数据库并经 `Gateway.ExternalOrderNo` 生成新单号（微信 `W{seq}`、支付宝 `A{seq}`）；查单与后台手动补单均直接读取 `pay_seq` 还原最新单号；
   - 支付成功转正时，正式单同时持久化 `orders.pay_mch_id`（收款商户号快照）与 `orders.channel_out_trade_no`（实际提交给渠道的商户订单号，如 `...W1`）。
4. **重复付款复制生成新正式订单（双单有效、取消自动退款）**：
   - 同一笔订单在 3 天内被重复支付且产生新渠道流水号时，先按唯一部分索引 `(pay_channel, channel_trade_no) WHERE channel_trade_no <> ''` 判重，再锁原单复制生成一笔新的独立正式订单（新订单号、`duplicate_of_order_no` 指向原订单、不复制优惠券、按第二笔付款填写渠道/商户号/流水/金额），同样正常履约发放权益并回调子系统（载荷携带 `duplicateOfOrderNo`），由后台按需手动退款。
5. **全异步退款两阶段状态机、失败回滚与 Worker 7 天窗口对账**：
   - 第三方渠道退款优先使用 `orders.channel_trade_no`（`transaction_id`），缺失时兜底 `orders.channel_out_trade_no`，不再使用主订单号；两者均空则拒绝并提示先执行「同步支付状态」；
   - 微信退款受理态（`PROCESSING`）保持订单 `2=退款中`、退款单 `1=处理中`；收到 `REFUND.CLOSED` / `REFUND.ABNORMAL` 异步通知或 Worker 对账返回 `ErrRefundFailed` 时，自动原子回滚订单至 `1=已支付` 并标记退款单 `3=失败` 允许重退；
   - Worker `orderReconciler` 经 `ListProcessingBetween` 将 7 天下界直接下推至 PostgreSQL 查询，且仅在 `MarkRefunded` 影响行数 > 0 时才投递 `product.order.refunded`。
6. **回调安全与本地联调支持**：
   - 微信回调强制校验 `Wechatpay-Timestamp` 与当前时间偏差 `<= ±5 分钟` 防重放，并校验解密后 `mchid`/`appid` 与收单账号一致；
   - `config.yaml` 新增仅非生产环境生效的 `payment.wechat_api_base` 用于本地四服务真实联调（`prod`/`production` 自动忽略）。

---

## 3. 核心模块索引

- 共享模型与加解密：[payment_account.go](file:///e:/wwwroot/zhourenlier/new/server/model/payment_account.go)、[gateway.go](file:///e:/wwwroot/zhourenlier/new/server/pkg/paygateway/gateway.go)、[crypto.go](file:///e:/wwwroot/zhourenlier/new/server/pkg/paygateway/crypto.go)
- 微信 APIv3 网关驱动：[server/pkg/paygateway/wechat/](file:///e:/wwwroot/zhourenlier/new/server/pkg/paygateway/wechat/README.md)
- 公共网关与轻量收银台：[webhook_wechat.go](file:///e:/wwwroot/zhourenlier/new/server/services/common/internal/biz/webhook_wechat.go)、[oauth_callback.go](file:///e:/wwwroot/zhourenlier/new/server/services/common/api/v1/oauth_callback.go)、[checkout.html](file:///e:/wwwroot/zhourenlier/new/server/services/common/templates/checkout.html)
- 用户端与管理端用例：[order_pay_wechat.go](file:///e:/wwwroot/zhourenlier/new/server/services/api/internal/biz/commerce/order_pay_wechat.go)、[payment_account.go](file:///e:/wwwroot/zhourenlier/new/server/services/admin/internal/biz/commerce/payment_account.go)、[order.go](file:///e:/wwwroot/zhourenlier/new/server/services/admin/internal/biz/commerce/order.go)
- 后台页面：[PaymentAccountsPage.vue](file:///e:/wwwroot/zhourenlier/new/frontend/apps/admin/src/modules/payment/PaymentAccountsPage.vue)、[PlanPaymentFields.vue](file:///e:/wwwroot/zhourenlier/new/frontend/apps/admin/src/modules/plan/PlanPaymentFields.vue)
