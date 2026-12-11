# 前端双应用

FE-ARCH-001 将前端固定为两个完全隔离的 Vue 3 应用：

- `apps/admin`：仅支持 PC 的后台管理端，使用 Element Plus，连接默认地址 `http://localhost:8001` 的管理 API。
- `apps/web`：同时维护 PC 与 Mobile 页面的业务前端，不使用 Element Plus，连接默认地址 `http://localhost:8000` 的用户 API。

每个应用独立拥有 `package.json`、`package-lock.json`、Vite/TypeScript/ESLint/Vitest 配置、源码、测试、资源、构建产物和私有同名 `@project/api-client`。`frontend/` 根目录不包含 npm workspace、运行时代码、共享组件、共享工具、共享配置或集中测试。禁止跨应用导入、跨应用 `file:` 依赖以及引用已移除的 `frontend/packages`、`frontend/tests` 或 `frontend/scripts`。

唯一允许共同消费的输入是仓库级治理规则和 `server/third_party/openapi/openapi.yaml`；它们不能作为运行时代码被应用导入。页面访问服务必须经过所属应用的 `@project/api-client`。

从应用目录独立执行安装、开发、检查和构建。仓库级 `task frontend:install` 依次安装两个应用；`task frontend:check` 和 `task validate` 依次汇总其独立检查。所有新非空目录都要提供 `README.md`，说明职责、允许内容、禁止事项和维护方式。
