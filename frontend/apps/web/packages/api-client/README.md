# 用户端可移植 SDK (`@project/api-client`)

零框架依赖、可整体拷贝或独立构建（`npm run build` 输出 ESM + `.d.ts`）的客户端业务 SDK。

## 目录结构

- `platform/`：运行时适配器（`browser.ts` 为浏览器实现，`memory.ts` 供测试/Node/SSR，uni-app 与小程序按 `types.ts` 替换适配器即可）
- `core/`：平台无关 HTTP 传输层、`ApiError` 与 `WebErrorCode` 常量
- `session/`：按 `productKey` 隔离持久化双 Token、提前 5 分钟主动刷新、`401 TOKEN_EXPIRED` 单飞重放及失效自动清理
- `modules/`：按业务域分组（`auth`、`oauth`、`captcha`、`user`、`storage`、`event`、`plan`、`system`）
- `enums/`：用户状态、设备系统、推广事件与套餐类型（`PLAN_TYPE` / `PLAN_DURATION_UNIT`）枚举及中文映射

## 快速接入（浏览器）

```ts
import { createBrowserPlatform, createWebSdk } from '@project/api-client';

const sdk = createWebSdk({
  baseUrl: 'https://api.example.com',
  productKey: 'test',
  platform: createBrowserPlatform(),
  onSessionInvalid: (reason) => {
    // reason: 'kicked' | 'revoked' | 'expired' | 'reused'
  },
  onMaintenance: (info) => {
    // 展示单产品维护公告
  },
});

await sdk.ready;
await sdk.auth.login({ username: 'alice', password: 'Password123!' });
const me = await sdk.user.me();
```

## 移植至 uni-app / 小程序

仅需实现 `PlatformAdapter`（用 `uni.getStorage` / `uni.setStorage` / `uni.request` 封装 `storage`、`device`、`http: HttpClient`），即可复用全部认证、双 Token 刷新、错误码与业务模块，核心层完全不依赖 `fetch`/`Response`/`DOMException` 或任何浏览器全局对象。
