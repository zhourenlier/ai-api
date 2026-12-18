# 多子产品开发/测试联调沙盒（Web）

`frontend/apps/web` 是资源独立的 Vue 3 **多子产品通用开发与测试联调沙盒**（默认开发端口 `5174`；用户 API 默认地址 `http://localhost:8000`，可通过 `VITE_API_BASE_URL` 覆盖）。

## 核心定位与访问限制

- **仅限本地开发与测试环境使用**：仅在 Vite `dev`、`MODE=development|dev|local|test` 或显式配置 `VITE_ENABLE_DEV_WEB=true`（如 `npm run build:test`）时放行；默认生产构建（`npm run build`）在 `AppRoot.vue` 根级拦截并显示“仅限本地开发与测试环境访问”，不挂载业务路由且不发起任何 API 请求。
- **兼容所有子产品，默认 `test`**：解析优先级为 `URL ?product_key=<key>（兼容 ?productKey） → 浏览器 localStorage 缓存（project_web_product_key） → 默认 test`。
- **一次传入、跨页直用与无缝切换**：只要任意页面 URL 接收过一次合法 `product_key`，立即持久化缓存到浏览器 `localStorage`，后续跳转到其他页面或无参刷新均可直接使用；顶栏与 `503` 维护遮罩页均支持无刷新切换子产品，并按 `product_key` 独立隔离客户端 JWT Token。

## 隔离与双端交付红线

- 本目录独立维护 package/lock、Vite、TypeScript、ESLint、测试、源码、资源、构建产物和私有 `packages/api-client`。禁止引用 `apps/admin` 或前端根共享源码，禁止安装或使用 Element Plus，禁止手写 `fetch`/`axios`。
- 每条路由必须同时交付 PC 与 Mobile 组件、布局、样式、素材和测试；两端只能共享本应用内部无展示依赖的路由、Pinia 状态、领域 composable 和 API Client。
- 视口不超过 767px 使用 Mobile；更宽视口根据移动/平板 UA（含 iPadOS 兼容判定）选择 Mobile，否则使用 PC。
