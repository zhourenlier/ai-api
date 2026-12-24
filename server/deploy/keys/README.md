# 本地运行时密钥目录 (`server/deploy/keys`)

## 职责

存放本地开发或部署环境生成的传输层混合加密 RSA-2048 私钥 PEM 文件（如 `crypto_private.pem`）。

## 安全红线

- 本目录下的所有 `*.pem` 私钥文件均已加入根 `.gitignore`，**严禁通过任何方式提交至 Git 仓库**。
- 可通过 `go -C server run ./cmd/cryptokey -out deploy/keys/crypto_private.pem` 生成新密钥。
