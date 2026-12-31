# 管理员产品数据范围规格（ADMIN-DATA-SCOPE-001）

## 1. 背景与业务规则

在多产品 SaaS 平台中，不同业务线管理员仅应操作授权产品的数据，避免跨产品越权查看或误操作：

1. **按管理员组配置产品范围**：
   - `admin_roles.all_products = true`（默认值）：允许访问全部产品（含未来新建产品），兼容全部存量管理员组；
   - `admin_roles.all_products = false`：仅允许访问 `admin_group_products(group_id, product_id)` 中绑定的产品集合（空集合表示无任何产品子库访问权限）；
   - `root` 管理员组（`is_root = true`）恒定拥有全部产品权限且受保护不可修改。
2. **多组并集（Union）原则**：
   - 管理员同时属于多个组时，只要任一组为 `root` 或 `all_products = true` 即拥有全部产品权限；否则取各组绑定 `product_id` 的并集。
3. **强制拦截与平台接口收敛**：
   - `admin` 服务的 `ProductScopedAuth` 路由组按 `ResolveProduct → CheckProductScope` 顺序挂载，未授权产品在打开产品子库连接前直接短路返回 `403 PRODUCT_FORBIDDEN`（覆盖 `/admin/v1/batch/query` 子请求）；
   - 平台级接口 `GET /admin/v1/products/options`、`/admin/v1/products*` 与 `/admin/v1/maintenance-notices*` 均按当前管理员授权范围自动过滤或拦截越权写操作。

---

## 2. 数据库变更

主库迁移：[20261231000001_add_admin_group_product_scope.sql](file:///e:/wwwroot/zhourenlier/new/server/migrations/master/20261231000001_add_admin_group_product_scope.sql)

- `admin_roles` 新增 `all_products BOOLEAN NOT NULL DEFAULT TRUE`。
- 新增关联表 `admin_group_products(group_id BIGINT, product_id BIGINT, PRIMARY KEY (group_id, product_id))` 及反向查询索引 `idx_admin_group_products_product_id`。

---

## 3. 回滚策略

- 存量组默认 `all_products = TRUE`，升级零破坏；回滚时只需回退应用代码版本，严禁物理删表或删列。
