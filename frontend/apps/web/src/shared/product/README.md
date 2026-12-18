# 多子产品上下文共享模块

本目录存放 Web 联调沙盒的多子产品上下文状态与浏览器缓存管理（`product-context.ts`），供 PC 与 Mobile 两端共享。

## 职责与边界

- 按 `URL ?product_key → localStorage 缓存 → 默认 test` 优先级解析当前 `X-Product-Key`。
- URL 只要接收一次合法 `product_key` 即写入浏览器 `localStorage` 持久化缓存，后续不同页面免带参数直接使用。
- 按 `product_key` 隔离客户端登录 JWT Token，避免跨产品切换触发 401 令牌冲突。
- 严禁导入 PC/Mobile 展示组件或样式。
