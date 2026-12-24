# 内部鉴权工具包 (`server/pkg/internalauth`)

## 职责

提供面向内部子系统的 `sysKey` 短时效 HS256 JWT 签发与验签能力，以及纯算法访问控制校验（禁止路由黑名单、来源 IP/CIDR 白名单、授权产品范围与密钥轮换支持）。

## 暴露能力

- `Sign(SignInput)`：签发带头部 `kid`（子系统标识）与 `iss="internal"` 的短时效 JWT。
- `NewVerifier(Config)` / `(*Verifier).Verify(VerifyRequest)`：按“禁止路由 → 子系统启停 → IP 白名单 → 多密钥验签与时效 → 产品范围”顺序执行校验。
- `DefaultDeniedRoutes`：内置强绑定密码或设备会话的核心禁止路由黑名单，与配置项 `internal_auth.denied_routes` 自动合并生效。
- `MatchIP`、`MatchProduct`、`MatchRoutePattern`：无状态规则匹配工具函数。

## 依赖边界与禁止事项

- 仅依赖 Go 标准库与 `github.com/golang-jwt/jwt/v5`。
- 严禁依赖 `services/*`、`data/*`、Ent、Gin 或 Redis。
