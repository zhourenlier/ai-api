# 管理端应用

Admin 是资源独立的 Vue 3 PC 后台，默认开发端口为 5173；管理 API 默认地址为 `http://localhost:8001`，可通过本应用的 `VITE_API_BASE_URL` 覆盖。

本目录独立维护 package/lock、Vite、TypeScript、ESLint、测试、源码、资源、构建产物和 `packages/api-client`。只允许引用本目录资源和唯一 OpenAPI 生成输入，禁止引用 `apps/web` 或前端根共享源码。

Element Plus 仅在 Admin 使用并按需导入。应用只兼容不小于 1024px 的 PC；更小视口显示不支持终端状态。菜单、路由和页面动作统一按 ADMIN-001 权限矩阵控制，服务端仍是最终授权方。

新增模块和目录必须补充 README、权限说明、页面状态及应用内测试。安装、开发、检查和构建命令均从本目录执行。

## 本地命令

```powershell
npm install --workspaces=false
npm run api:generate
npm run dev
npm run check
```

允许内容：后台页面、Admin 私有 API Client、Admin 专属工具配置、测试和静态资源。

禁止事项：引用 `../web`、前端根共享运行时代码、手写 HTTP、真实密钥、构建产物和依赖目录。

维护方式：OpenAPI 更新后先重新生成本应用类型；新增 ADMIN-001 页面时，在同一变更中补齐权限注册、加载/空/失败状态、测试和本 README 所列隔离约束。
