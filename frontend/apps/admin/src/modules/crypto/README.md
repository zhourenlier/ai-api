# 加解密调试模块 (`frontend/apps/admin/src/modules/crypto`)

## 职责

提供管理后台受 `system.crypto.debug` 权限控制的传输层混合加密（`RSA-OAEP-2048 + AES-256-GCM`）在线调试工具，支持生成标准请求密文信封及还原抓包请求/响应密文明文。

## 文件划分

- `useCryptoDebugPage.ts`：页面响应式状态、JSON 校验与私有 `@project/api-client` 调用封装。
- `CryptoDebugPage.vue`：双栏调试视图（左：请求加密；右：请求/响应解密）。

## 依赖边界与禁止事项

- 所有后端通信必须经 `@project/api-client`（`encryptCryptoPayload` / `decryptCryptoPayload`）调用，严禁手写 `fetch`/`axios`。
