# SDK 目录说明

- `core/`：平台无关的 HTTP 传输层（`transport.ts`）、客户端传输加解密（`crypto.ts`）、URL 查询参数序列化（`query.ts`）、统一 `ApiError` 与业务错误码常量。
- 严禁依赖 Vue/Pinia 或直接访问 `window`/`localStorage`/`navigator`。
