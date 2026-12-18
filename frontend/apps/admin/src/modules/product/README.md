# 管理端产品管理模块 (`src/modules/product`)

## 职责

维护平台级产品元数据、异步建库状态轮询、手动重新建库与全局顶部产品切换状态（`useAdminProductStore`）。

## 边界

- 仅通过 `@project/api-client` 调用主库 `/admin/v1/products*` 接口，严禁手写网络请求。
- 产品切换器仅展示 `ready` 状态产品，切换后通过 `currentProductKey` 自动注入所有产品域请求的 `X-Product-Key`。
