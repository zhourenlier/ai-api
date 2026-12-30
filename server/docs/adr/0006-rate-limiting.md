# ADR 0006：Redis 原子限流、本地有界降级与 HTTP 429 响应契约

- 状态：Accepted
- 日期：2026-12-30

## 背景

随着平台向多产品 SaaS 商用形态演进，用户端高频与公开接口（登录、注册、短信/邮件验证码、滑动拼图挑战、领券/兑券、下单与收银台拉起、事件上报、`/batch/query`）及管理端登录接口直接暴露在公网流量下，面临突发洪峰、撞库、恶意刷单与刷短信等风险。

现有体系下存在两类缺口：
1. 仅短信发送前置了滑动拼图校验，缺少覆盖多维度（IP、设备码、用户、手机号、产品、开放应用）的通用限流防护；
2. HTTP 状态码白名单未包含 `429 Too Many Requests`，调用方无法以标准语义识别限流与退避重试时间；同时在外部托管 Redis 短暂抖动或超时时，若直接返回 `500/503` 会放大 Redis 故障半径，若完全放行则会直接击穿 PostgreSQL 多产品连接池。

## 决策

1. **分层与导入边界（严守 `check-import-boundaries.go`）**：
   - 全仓库仍仅允许 `server/pkg/redisx` 导入 `github.com/redis/go-redis/v9`；在 `pkg/redisx` 定义平台无关的 `RateLimiter` 窄接口（如 `Allow(ctx, rule, key) (Decision, error)`）及其 Redis 原子 Lua 实现；
   - 所有限流 Key 统一在 `pkg/redisx/keys/` 按业务域构造并自动附加全局 `data.redis.prefix`（统一格式 `{prefix}:rl:{scope}:{dimension}:{id}`）；
   - `server/pkg/httpmw` 仅依赖 `RateLimiter` 窄接口提供可插拔 Gin 限流中间件，不依赖 `go-redis`、`data/*` 或具体业务服务。
2. **Redis 原子算法与跨版本兼容（严守 `AI_PITFALLS.md` 第 6 条）**：
   - 采用单次 `EVALSHA`（`NOSCRIPT` 自动回退 `EVAL`）实现原子滑动窗口/令牌桶计数，单次 RTT 返回 `{allowed, remaining, retry_after_ms, reset_ms}`；
   - Lua 脚本严禁使用 `SET ... KEEPTTL`、`GETDEL` 等 Redis 6.0/6.2+ 专有指令，确保开发/测试/生产各版本 Redis 完全兼容。
3. **Redis 故障自动降级至进程内有界限流器**：
   - 当外部 Redis 未配置或读写超时（遵循 `data.redis` 快速超时配置）时，不得向客户端返回 `500` 也不得裸奔放行，而是自动降级至进程内**分片有界 LRU 令牌桶**（容量上限受控并带 TTL 回收，防止随机伪造 IP/设备码导致内存泄漏）；
   - 降级期间记录脱敏 `WARN` 日志并累加可观测性指标 `rate_limit_redis_fallback_total`。
4. **多维度规则与中间件挂载顺序**：
   - 支持按路由组配置的 4 层维度：路由/全局级 → 客户端真实 IP 级 → 产品级（`productId`，挂于 `ResolveProduct` 之后） → 设备/用户/手机号/开放应用级；内部受信任 `sysKey` 调用走独立额度；
   - 所有 HTTP 限流中间件统一挂载在 **`CryptoTransport` 之前**，防止超限请求白白消耗大包体 RSA/AES 解密 CPU。
5. **标准 HTTP `429` 响应契约**：
   - 全系统 HTTP 状态码白名单正式扩展为 `200/201/202/400/401/403/404/409/429/500/503`（由 `check-contract.go` 自动校验）；
   - `429` 仅允许使用两个语义业务码：瞬时速率超限返回 `RATE_LIMITED`，周期配额/业务额度耗尽返回 `QUOTA_EXCEEDED`；禁止用 `403` 冒充限流；
   - 触发 `429` 时必须通过 `httpx.TooManyRequests` 写入正整数秒 `Retry-After` 响应头（不足 1 秒向上取整为 `1`），响应体保持统一信封 `{ code, message, data: null, requestId }`。

## 备选方案对比

1. **纯内存单机限流**：多实例水平扩容时各节点配额独立漂移，无法约束全局短信/下单速率，仅适合作为 Redis 异常时的降级兜底。
2. **Redis 故障直接 Fail-Close（返回 503）**：放大缓存基础设施故障半径，违反项目“Redis 异常可降级不阻断核心可用性”原则。
3. **沿用 `403 RATE_LIMITED` 不新增 `429`**：客户端与网关难以区分权限拒绝与可退避重试的限流错误，违背 HTTP 标准语义。

## 影响、风险与回滚

- **影响**：更新 `AGENTS.md`、`OPS_DEVELOPMENT_RULES.md`、`server/docs/02-api-contract.md`、`openapi.yaml`、`check-contract.go`、`pkg/httpx` 及 `admin`/`api` 领域错误映射；后续在序号 3（`RATE-LIMIT-001`）与序号 20（开放 API）按本决策落地具体中间件与规则配置。
- **风险**：若代理层未正确配置 `TrustedProxies`，按 IP 限流可能误伤出口网关共享 IP；实施阶段须显式配置可信代理网段并支持观察模式（dry-run）。
- **回滚**：支持通过配置 `rate_limit.enabled: false` 一键关闭或切回观察模式，无数据库结构变更。
