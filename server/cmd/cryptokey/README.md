# RSA 私钥生成命令 (`server/cmd/cryptokey`)

## 职责

生成用于传输层混合加密（`RSA-OAEP-2048 + AES-256-GCM`）的 PKCS#8 PEM 格式 RSA 私钥文件。

## 使用方式

```bash
go -C server run ./cmd/cryptokey -out deploy/keys/crypto_private.pem
```

## 依赖边界与禁止事项

- 仅依赖 `pkg/cryptox` 与标准库。
- 生成的 `.pem` 私钥文件严禁提交至 Git 仓库。
