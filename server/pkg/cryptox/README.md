# 传输层混合加密工具包 (`server/pkg/cryptox`)

## 职责

提供基于 `RSA-OAEP-2048 (SHA-256)` + `AES-256-GCM` 的请求参数解密、响应 `data` 加密以及管理端加解密调试所需的底层密码学封装。

## 暴露能力

- `NewFromPrivateKeyFile` / `NewFromPrivateKeyPEM` / `NewFromPrivateKey`：加载单密钥对并派生 SPKI PEM 公钥。
- `GeneratePrivateKey`：生成 PKCS#8 PEM 格式的 RSA-2048+ 私钥。
- `(*Cipher).EncryptRequest` / `(*Cipher).DecryptRequest`：请求密文信封 `{key, iv, data}` 加解密。
- `(*Cipher).WrapKey` / `(*Cipher).UnwrapKey`：RSA-OAEP-SHA256 密钥包裹与解包（用于 GET 请求头 `X-Encrypt-Key` 与调试解包）。
- `EncryptResponseData` / `DecryptResponseData`：响应 `data` 字段 `{enc: "v1", iv, ct}` 加解密。

## 依赖边界与禁止事项

- 仅依赖 Go 标准库 `crypto/*`、`encoding/*`、`os`、`strings`。
- 严禁依赖业务服务、数据层、Ent、Gin 或 Redis。
- 严禁在仓库中提交任何真实私钥 PEM 文件。
