# 全局限流与防刷体系（`RATE-LIMIT-001`）

- 关联架构决策：[0006-rate-limiting.md](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0006-rate-limiting.md)
- 覆盖服务：`api`（`:8000`）、`admin`（`:8001`）、`pkg/redisx`、`pkg/httpmw`、`frontend/apps/admin` 与 `frontend/apps/web` 私有 `@project/api-client`。

## 1. 已确认业务决策

1. **Redis 原子令牌桶（5.x 兼容）**：
   - 在 `server/pkg/redisx/ratelimit.go` 中以纯 `HMGET` / `HMSET` / `PEXPIRE` 实现单 RTT Lua 原子令牌桶（Go 端传入 `nowMs`，禁用 `KEEPTTL` / `GETDEL` / `TIME`），优先 `EVALSHA`，遇 `NOSCRIPT` 自动回退 `EVAL`。
2. **Redis 异常自动降级至 16 分片有界 LRU**：
   - 未配置 Redis 或读写异常/超时时，绝不抛 `500` 也不裸奔放行，自动降级为进程内纯标准库 16 分片有界 LRU 令牌桶（默认每分片上限 `1024`，总上限 `16384`），按 30s 节流窗口写脱敏 `WARN` 日志并累加 `rate_limit_redis_fallback_total`。
3. **`CryptoTransport` 前置防 DoS + 业务层脱敏手机号/邮箱维度**：
   - `api` 路由组按 `ResolveProduct → CheckMaintenance → [InternalOnlyAuth | OptionalUserAuth | OptionalUserAuth+RequireUserAuth] → ResolveDevice → RateLimit → CryptoTransport` 顺序挂载，超限请求在解密前即返回 `429` 短路；
   - `phone` / `email` 维度在 `SmsUsecase`、`EmailUsecase`、`UserUsecase.LoginByPhone` 与 `LoginByEmail` 解密归一化后经 `IdentityRateGuard` 校验，Key 内统一 SHA-256 摘要（不存明文 PII）。
4. **`sysKey` 内部独立额度 & `/batch/query` 不绕过**：
   - `principal.Internal == true` 且带 `ClientID` 时跳过公网 IP/设备/用户/手机/邮箱桶，走独立高额度 `syskey` 桶（默认 `600/1m`，`burst=120`）；
   - `/batch/query` 外层执行批处理限流，内层子请求继续执行目标路由限流防绕过，单个子项超限返回 `status: 429`。
5. **安全边界与标准 `429` 响应契约**：
   - 显式配置 `server.http.trusted_proxies` / `admin.http.trusted_proxies`（默认 `[]` 禁用信任任意转发头防 IP 伪造）；
   - `Access-Control-Expose-Headers` 补充 `Retry-After`，确保浏览器跨域 `fetch` 可读退避秒数；
   - 触发限流统一经 `httpx.TooManyRequests` 返回 HTTP `429` + `RATE_LIMITED` / `QUOTA_EXCEEDED` + 正整数秒 `Retry-After`；
   - Admin 与 Web 双端私有 SDK 的 `ApiError` 均新增 `retryAfterSeconds: number | null`（兼容正整数秒与 HTTP-date）及 `isRateLimited`  getter；Web SDK 新增 `kind: 'rate-limited'`。

## 2. 配置与应急回滚

- 全局开关 `ratelimit.enabled`（默认 `true`），观察模式 `ratelimit.dry_run`（默认 `false`），内置覆盖首批 23 条关键 `POST` 路由（可在 `config.yaml` 中按 `method + path` 覆盖或关闭单条规则）；
- 紧急回滚：设置 `ratelimit.enabled: false` 或切换 `ratelimit.dry_run: true` 即可，无数据库结构变更。

## 3. 运行指标

- `rate_limit_allowed_total`
- `rate_limit_blocked_total`
- `rate_limit_dry_run_would_block_total`
- `rate_limit_redis_fallback_total`
