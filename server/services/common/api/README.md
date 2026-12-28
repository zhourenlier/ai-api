# Common 服务路由层 (`server/services/common/api`)

## 职责

注册公共网关服务的全部路由：健康检查、轻量公共支付页 `GET /pay/:product_key/:order_no`、第三方支付/退款异步通知 `/webhooks/:provider/*` 及预留网页授权回跳桥 `/oauth/:provider/callback`。
