# 管理 API 路由

仅组织路由组、零信任鉴权/审计中间件与模块 Handler 注册。允许依赖 `api/v1`、`pkg/httpmw` 和 Gin；禁止访问 Biz、Repository、数据层或 Ent。路由路径、方法和权限码必须与 OpenAPI 保持一致。

## 路由分组边界（`router.go`）

- `registerPublicRoutes`：免登公开接口（健康检查、管理员登录）。
- `registerPlatformAuthRoutes`：必须认证的平台主库管理接口（挂载 `Authenticate`，不受产品子库状态或维护模式拦截）。
- `registerProductScopedAuthRoutes`：必须认证且绑定 `X-Product-Key` 的产品子库业务接口（按 `Authenticate -> ResolveProduct -> [Audit] -> Authorize` 顺序挂载）。
- 写操作统一经 `RouteMiddlewares.auditAuth(permission, action, targetType, handler)` 声明唯一权限码，确保审计包裹权限拒绝且杜绝权限码双写不一致。
