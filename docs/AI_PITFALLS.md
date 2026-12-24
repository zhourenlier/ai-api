# AI 开发踩坑防呆规则库（新会话必读）

本文件记录本项目在架构审查、本地真机 E2E 与高并发场景中真实踩过或检出的工程隐患与避坑铁律。**每次 AI 开启新会话编写或重构代码前，必须对照本清单自查，严禁重复犯错。**

---

## 1. PostgreSQL 事务中止陷阱（`25P02`）与并发唯一冲突重试

- **反例（严禁）**：在同一个 `WithTx` 事务内部捕获 `23505` 唯一约束冲突（如随机用户名碰撞、并发首次建号）后直接 `for` 循环重试下一条 SQL。
- **根因**：PostgreSQL 中一旦事务内任意一条 SQL 报错（未建 `SAVEPOINT`），整个事务立即进入 `aborted` 状态，后续语句全部报 `25P02: current transaction is aborted, commands ignored until end of transaction block`。
- **正例（强制）**：
  - 将冲突重试循环写在 **`WithTx` 外层**，每次重试开启全新干净事务；
  - 并发首次自动注册/绑定（手机号首登、小程序/扫码首登）遇到 `23505` 时，在外层重试或回查已落库记录直接返回，保证幂等而非向客户端抛 `409`。

## 2. 全局配置池修改/停用时的级联缓存失效

- **反例（严禁）**：只在「产品级配置保存」接口清理 `product_cfg:{product_id}` Redis 缓存，而在修改或停用「全局资源池」（如 `oauth_apps` 改密、改 `redirectUri`、停用 `status=0`）时忘记清理引用方的缓存。
- **根因**：多对多或全局池被多个产品引用时，单改全局表会导致已缓存的产品继续使用旧密钥或已停用配置长达整个 TTL 周期（如 5 分钟）。
- **正例（强制）**：全局资源变更/停用提交后，必须反查所有引用该资源的 `product_id` 列表并逐一主动删除对应 Redis 缓存 Key。

## 3. 第三方 SDK 隐藏的无超时全局 HTTPClient 与错误细分

- **反例（严禁）**：将带超时的 `http.Client` 或 `timeout` 存入结构体却未真正传递给第三方 SDK（如 `silenceper/wechat/v2` 默认走无超时 `http.DefaultClient`、`douyin-openapi-sdk-go` 同步调用不接受 `context.Context`）；或将第三方换票的所有错误一刀切映射为 `401 INVALID_OAUTH_CODE`。
- **正例（强制）**：
  - 所有外部 SDK 调用必须显式派生 `context.WithTimeout(ctx, timeout)`（不支持 `ctx` 的同步 SDK 用缓冲 goroutine + `select <-callCtx.Done()` 守护超时）；
  - 精准区分网络超时/连接异常（映射 `503 OAUTH_UPSTREAM_UNAVAILABLE`）与业务票据无效（映射 `401 INVALID_OAUTH_CODE`）。

## 4. Repository → Biz 隐式 Ent 类型泄漏

- **反例（严禁）**：Repository 方法签名返回 `*ent.Xxx` 指针给 `biz`，虽然 `biz` 未显式写 `import ".../ent"`（可能逃过静态导入图检测），但通过 Go 类型推导直接访问了 Ent 实体字段。
- **正例（强制）**：Repository 向 `biz` 返回的所有结果一律转换为纯领域结构体或仓储只读 Record（如 `OAuthAppRecord`），绝不跨层传递 `*ent.*` 指针。

## 5. 列表关联计数杜绝循环内 N+1 `COUNT(*)`

- **反例（严禁）**：在列表查询的 `for` 循环内逐条调用 `CountByXxxID(ctx, row.ID)`，产生 `1 + N` 条 SQL。
- **正例（强制）**：使用单条 `Where(...In(ids...)).GroupBy(...).Aggregate(ent.Count()).Scan(...)` 批量聚合为 `map[int]int` 后再组装 DTO。

## 6. Redis 跨版本兼容（Lua 禁用 Redis 6+ 专有指令）与一次性票据设备绑定

- **反例（严禁）**：
  - 在 Lua 脚本中使用 `SET ... KEEPTTL` 或 `GETDEL`（在本地 Windows 低版本 Redis 5.x 下会直接报 `503` 语法错误）；
  - 一次性 `state` / 验证码票据只校验了 `productId`，未校验 `deviceCode` 一致性。
- **正例（强制）**：
  - Lua 脚本统一使用全版本兼容写法：`PTTL + SET ... PX`、`GET + DEL`；
  - 所有一次性票据（滑块挑战/票据、OAuth `state`）同时绑定 `productId + deviceCode`（已登录场景再绑 `userId`），消费时逐项强校验。

## 7. OpenAPI 契约与 Gin 路由门禁硬规则（`check-contract.go`）

- 仅允许使用 `GET`、`POST`、`PATCH`、`DELETE`（禁用 `PUT`），路径参数仅允许 `:id`（OpenAPI 对应 `{id}`），禁止使用 `/:provider/` 等非 `:id` 路径参数；
- Gin 路由是否挂载 `requireAuth` 必须与 OpenAPI `security` 是否非空 100% 一致：**未登录态登录接口与已登录态绑定接口必须拆分为独立路由**，禁止在同一公开路由上靠手动解析可选 Token 混用登录与绑定。

## 8. 第三方开放平台实战避坑清单

- **微信公众号 H5（`snsapi_base`）**：静默授权模式下仅调用 `GetUserAccessToken` 获取 `openid`（同主体下自动含 `unionid`），**严禁调用 `GetUserInfo`**，否则必触发微信 `48001` 权限报错；
- **QQ 互联（`100048`）**：未在 QQ 互联后台审批通过 UnionID 的应用请求 `/oauth2.0/me?unionid=1` 会报 `100048`，SDK 必须自动无感降级重取纯 `openid` 并打印 `WARN` 日志；
- **微信小程序/小游戏首次无 `UnionID`**：全新用户首次静默 `wx.login()` 可能暂不返回 `unionid`，必须支持先按 `(provider, oauth_app_id, open_id)` 落库，后续拿到 `unionid` 时自动静默回填而不重复建号；
- **敏感会话凭证隔离**：微信小程序 `session_key` 与第三方 `AppSecret` 严禁下发给前端或明文打印到日志。
