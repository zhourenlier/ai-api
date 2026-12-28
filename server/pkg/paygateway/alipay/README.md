# 支付宝支付网关驱动 (`server/pkg/paygateway/alipay`)

## 职责

基于 `github.com/smartwalle/alipay/v3` 实现 `paygateway.Gateway` 统一策略接口：
- 支持普通公钥模式与公钥证书模式双验签，支持沙箱与生产环境切换，内置按凭证指纹缓存的线程安全客户端池；
- 支持 `page`（PC 网页）、`wap`（手机 H5）、`app`（原生 SDK）、`qr`（当面付扫码）4 种支付形态；
- 严格执行 3 天临时单 `expire_at - 5m` 安全拉起窗，支持主动查单、关单、同步/异步退款及退款进度查询。
