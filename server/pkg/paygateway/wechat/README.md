# 微信支付 APIv3 网关驱动 (`server/pkg/paygateway/wechat`)

## 职责

基于 Go 标准库原生实现微信支付 APIv3（`WECHATPAY2-SHA256-RSA2048` + `AEAD_AES_256_GCM`）的 `paygateway.Gateway` 策略驱动，提供零外部后台协程泄漏的多账号收单与退款能力：

1. **五端统一下单**：支持 `jsapi`（微信公众号/微信内置浏览器）、`h5`（手机外部浏览器）、`miniapp`（微信小程序）、`app`（原生移动 App）与 `qr`（Native 扫码返回原始 `code_url`）。
2. **双验签模式兼容**：
   - `sign_mode = 1`（微信支付公钥模式，`PUB_KEY_ID_...` + 微信支付公钥 PEM，新商户推荐）；
   - `sign_mode = 2`（平台证书模式，支持手动配置证书 PEM 兜底或自动拉取 `/v3/certificates` 并在 6 小时有界缓存内自动轮换）。
3. **跨形态/跨渠道防单号冲突**：提供 `EncodeOutTradeNo` / `DecodeOrderNo` 子单号编解码，确保 3 天内跨形态切端关旧单后重拉不触发微信 `OUT_TRADE_NO_USED` / `ORDERCLOSED`。
4. **OpenID 换取辅助**：提供公众号 `sns/oauth2/access_token` 与小程序 `sns/jscode2session` 的 5 秒超时轻量换取方法。

## 依赖边界与禁止事项

- 仅依赖 Go 标准库、`project.com/model` 与 `project.com/pkg/paygateway`。
- 严禁依赖数据库层（`data/*`）、Ent 或任何业务服务（`services/*`）。
- 严禁在日志或错误消息中打印商户私钥或 APIv3 密钥明文。
