# 公共网关与支付页服务 (`server/services/common`)

## 职责

第 4 个独立常驻 HTTP 服务（默认监听 `:8002`，对应 `{common_url}`），严格对标 `services/api` 单向分层架构（`cmd/server → internal/server → api/router → api/v1 → internal/biz → internal/repository → data/pkg`），仅承载以下跨所有子产品的公共入口：

1. **统一公共支付页（轻量模板）**：`GET /pay/:product_key/:order_no`（通过 Go `embed.FS` 直出轻量响应式 HTML，同时作为支付宝/微信 H5 同步回跳 `return_url`；页面内所有订单拉取与支付发起均直接请求 `services/api`）。
2. **第三方支付与退款 Webhook 网关**：`POST /webhooks/:provider/notify/:account_code`、`POST /webhooks/:provider/refund-notify/:account_code`（免 `X-Product-Key`、免维护拦截、免传输加密，按 `:account_code` O(1) 定位账号密钥验签/解密并完成入账与退款流转）。
3. **跨产品第三方网页登录回跳桥（预留）**：`GET /oauth/:provider/callback`。

## 依赖边界与禁止事项

- **严禁在 `common` 中编写常规业务数据拉取接口**：一切商品/订单/优惠券/会员数据拉取与拉起支付均收口在 `services/api`。
- 严禁跨层依赖（`api/v1` 不得直连 `repository`/`data`，`biz` 不得导入 `gin`/`net/http`/`data`/`ent`）。
