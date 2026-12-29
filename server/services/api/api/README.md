# 用户 API 路由

仅组织 HTTP 路径、按授权边界划分的路由组及模块 Handler 注册。允许依赖 `api/v1`、`pkg/httpmw` 与公共 HTTP 能力；禁止访问 Biz、Repository、数据层或 Ent。

## 路由分组边界（`router.go`）

- `registerSystemPublicRoutes`：免 `X-Product-Key` 的系统级公开接口（健康检查、RSA 传输公钥）。
- `registerPublicRoutes`：产品级无需用户授权接口，挂载 `ResolveProduct -> CheckMaintenance -> InternalOnlyAuth -> ResolveDevice -> CryptoTransport`（完全忽略客户端残留 `Bearer` Token，仅对显式 `sysKey` 执行内部验签与黑名单审计）。
- `registerOptionalAuthRoutes`：产品级可选授权接口（验证码发送、事件上报、免登收银台、`batch/query`），挂载 `ResolveProduct -> CheckMaintenance -> OptionalUserAuth -> ResolveDevice -> CryptoTransport`。
- `registerRequiredAuthRoutes`：产品级必须授权接口，组级统一挂载 `ResolveProduct -> CheckMaintenance -> OptionalUserAuth -> RequireUserAuth -> ResolveDevice -> CryptoTransport`。
