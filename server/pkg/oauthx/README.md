# pkg/oauthx

本目录封装全平台共享的第三方登录 SDK 适配引擎与密钥加解密工具，属于无业务状态的基础设施包。

## 职责与暴露能力

- `crypto.go`：`SecretCipher` 基于 AES-256-GCM 对入库存储的第三方 `AppSecret` 与 Redis 缓存的小程序 `session_key` 进行对称加解密，并提供脱敏掩码生成。
- `types.go`：定义 `Provider` 统一接口、`Registry` 平台注册表、`AppCredentials` 与标准化 `Identity` 结果模型，并暴露 `ProviderSet` 供 Wire 注入。
- `wechat.go`：基于 `github.com/silenceper/wechat/v2` 实现微信 PC 网站扫码（`web`）、微信公众号内 H5 网页授权（`mp`，支持 `snsapi_userinfo` / `snsapi_base`）及微信小程序登录（`miniapp`，`Code2Session`）。
- `qq.go`：基于 `golang.org/x/oauth2` 实现 QQ 互联 PC 扫码登录，内置 `100048` 未开通 UnionID 自动无感降级为纯 `openid` 的自愈逻辑。
- `douyin.go`：基于字节官方 `github.com/bytedance/douyin-openapi-sdk-go` 实现抖音开放平台 PC 扫码登录。
- `kuaishou.go`：基于 `golang.org/x/oauth2` 实现快手开放平台 PC 扫码登录。

## 依赖边界与禁止事项

- 仅允许依赖 Go 标准库、`conf`、`model` 及第三方 OAuth SDK；
- 严禁依赖 `data/*`、`services/*` 或任何 Ent / 数据库 / Redis 客户端；
- 严禁在日志或错误文本中打印明文 `AppSecret` 或 `session_key`。
