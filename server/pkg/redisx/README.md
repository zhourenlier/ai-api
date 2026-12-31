# Redis 基础设施封装 (`server/pkg/redisx`)

## 职责

统一封装全服务共享的 Redis 连接池管理、高频查询缓存（防击穿/防穿透/防雪崩/故障降级）、分布式锁（Lua 原子解锁 + 可选 Watchdog 自动续期）及 Key 命名规范。

## 文件划分

- `client.go`：`Client` 连接池封装、前缀拼接、启动探活与未配置/不可达时的安全降级。
- `keys/`：独立子包（`pkg/redisx/keys`），按业务域单文件（`product.go`、`maintenance.go`、`user.go`）集中管理全系统缓存 Key 与分布式锁 Key，杜绝业务层手拼字符串。
- `cache.go`：`Cache` 与泛型 `GetOrLoad[T]`，内置 `singleflight`、空值哨兵、TTL 抖动与异常降级回源。
- `lock.go`：`Locker` 分布式锁，基于 `SET NX PX`、Lua 原子解锁/续期及可选 Watchdog 自动续期。
- `ratelimit.go` & `ratelimit_local.go`：`RateLimiter` 窄接口、Redis 5.x 兼容 Lua 原子令牌桶（`EVALSHA` + `NOSCRIPT` 回退）及故障自动降级至纯标准库 16 分片有界 LRU 令牌桶（见 ADR 0006）。
- `admin_security_store.go`：管理端登录失败锁定、TOTP 待绑定密文、两步登录一次性 Challenge 与步长防重放原子存储。
- `provider.go`：Wire `ProviderSet`，供 `admin` 与 `api` 服务装配使用。

## 依赖边界与禁止事项

- 仅允许依赖 `conf` 与标准库/`go-redis`，严禁依赖 `data/*` 或 `services/*`。
- 全仓库仅允许 `pkg/redisx` 直接导入 `github.com/redis/go-redis/v9`，其他任何包严禁绕过本包直连 Redis（由 `check-import-boundaries.go` 门禁强校验）。
- 缓存读取失败必须记录结构化告警并自动回源数据库，严禁让 Redis 抖动拖垮核心接口。
