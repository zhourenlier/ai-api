# 平台适配器 (`platform`)

- `types.ts`：定义 `StorageAdapter`、`LockAdapter`、`DeviceProvider`、`PlatformAdapter` 接口。
- `browser.ts`：浏览器实现（唯一允许直接访问 `localStorage`/`navigator` 的文件）。
- `memory.ts`：纯内存实现，供单元测试、Node 与 SSR 使用；移植至 uni-app / 小程序时参照 `types.ts` 实现自定义适配器。
