# 业务前端应用

Web 是资源独立的 Vue 3 业务前端，默认开发端口为 5174；用户 API 默认地址为 `http://localhost:8000`，可通过本应用的 `VITE_API_BASE_URL` 覆盖。

本目录独立维护 package/lock、Vite、TypeScript、ESLint、测试、源码、资源、构建产物和 `packages/api-client`。禁止引用 `apps/admin` 或前端根共享源码，禁止安装或使用 Element Plus。

每条业务路由必须同时交付 PC 与 Mobile 组件、布局、样式、素材和测试。两端只能共享本应用内部不含展示依赖的路由、Pinia 状态、领域 composable 和 API Client；PC/Mobile 不得互相导入展示资源，shared 不得反向依赖展示端。

视口不超过 767px 使用 Mobile；更宽视口根据移动/平板 UA（含 iPadOS 兼容判定）选择 Mobile，否则使用 PC。新增或改造功能时必须同步维护两端，安装、开发、检查和构建命令均从本目录执行。
