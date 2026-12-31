# TOTP 两步验证引擎 (`server/pkg/totp`)

## 职责

基于 Go 标准库零外部依赖实现 RFC 6238 / RFC 4226 谷歌验证器（TOTP 2FA）核心能力与 AES-256-GCM 密钥密文落库封装，供管理端认证与安全中心使用。

## 文件划分

- `totp.go`：生成 20 字节 Base32 随机密钥、构造 `otpauth://totp` 扫码 URI、生成与核验 6 位动态码（30 秒步长、支持 `±1` 时钟漂移并返回命中的 `timeStep` 供防重放）。
- `cipher.go`：`Cipher` 负责通过 SHA-256 派生 AES-256-GCM 密钥对管理员 TOTP 密钥执行版本化加密与解密。

## 依赖边界与禁止事项

- 仅依赖 Go 标准库，严禁引入 `data/*`、`services/*` 或任何第三方库。
- 严禁在日志中打印明文 TOTP 密钥或用户输入的动态验证码。
