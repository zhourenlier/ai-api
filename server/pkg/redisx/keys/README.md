# Redis Key 命名中心 (`server/pkg/redisx/keys`)

## 职责

集中定义全系统全部 Redis 缓存 Key 与分布式锁 Key，按**业务域单文件**拆分管理，杜绝业务代码手拼字符串引发 Key 冲突或失效遗漏。

## 文件划分

- `product.go`：产品元数据缓存 Key 及创建/建库分布式锁 Key。
- `maintenance.go`：单产品维护状态缓存 Key 及维护通知启停分布式锁 Key。
- `user.go`：产品子库用户缓存 Key 及注册防重分布式锁 Key。
- `sms.go`：统一短信验证码、冷却窗口、请求幂等键、自然日计数及手机号首次自动注册分布式锁 Key。
- `captcha.go`：滑动拼图挑战坐标与一次性核验票据逻辑 Key。
- `email.go` / `oauth.go` / `source.go`：邮箱验证码、第三方 OAuth 状态与推广渠道缓存 Key。
- `plan.go`：产品子库 C 端启用套餐列表与唯一套餐详情缓存 Key。

## 命名规范与扩展约定

- 逻辑 Key 不含全局环境前缀（全局 `data.redis.prefix` 由 `redisx.Client.Key()` 统一自动拼接）。
- 缓存 Key 格式：`<业务域>:<实体/维度>:<标识>`（如 `product:key:<product_key>`、`product:<product_id>:user:<user_id>`）。
- 分布式锁 Key 格式：`lock:<业务域>:<动作>:<标识>`（如 `lock:product:create:<product_key>`）。
- 后续新增业务域的缓存或锁 Key 时，在本目录下按独立业务域新增对应 `.go` 文件并保持完整中文注释。

## 依赖边界与禁止事项

- 仅允许依赖 Go 标准库，严禁依赖 `go-redis`、`data/*` 或 `services/*`。
