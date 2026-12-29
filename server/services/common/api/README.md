# Common 服务路由层 (`server/services/common/api`)

## 职责

按无状态公共网关的外部信任边界组织全部路由：

- `registerHealthRoutes`：无鉴权服务健康探活（`GET /health`、`GET /common/v1/health`）。
- `registerPublicPageRoutes`：基于 URL 票据或 HMAC `state` 自验的跨产品公共页面与回跳桥（`GET /pay/:product_key/:order_no`、`GET /oauth/:provider/callback`）。
- `registerWebhookRoutes`：基于第三方支付平台签名验真的异步支付与退款回调路由（`POST /webhooks/:provider/notify*`、`refund-notify*`）。
