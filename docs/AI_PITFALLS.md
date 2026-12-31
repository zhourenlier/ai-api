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

- 仅允许使用 `GET`、`POST`、`PATCH`、`DELETE`（禁用 `PUT`）；路径参数现支持通用语义化 `:param` 自动映射 OpenAPI `{param}`（正则 `:([A-Za-z][A-Za-z0-9_]*)`），其中主键 `:id` 仍统一使用 `httpx.ParsePathID` / `httpx.RequirePositivePathID` 解析；同时兼容 `/open/v1` 前缀路由（原路径以 `/open/v1` 开头或挂在 `open`/`openV1` 路由组时不强加 `/api/v1`）；
- 路由注册支持按业务域拆分至 `services/{admin,api}/api/router*.go`（受保护分组按 `registerRequiredAuth*` / `registerPlatformAuth*` / `registerProductScopedAuth*` 前缀识别，管理端公开分组按 `registerPublic*` 前缀豁免写审计）；Gin 路由是否受保护必须与 OpenAPI `security` 是否非空 100% 一致：**未登录态登录接口与已登录态绑定接口必须拆分为独立路由**，禁止在同一公开路由上靠手动解析可选 Token 混用登录与绑定。

## 8. 第三方开放平台实战避坑清单

- **微信公众号 H5（`snsapi_base`）**：静默授权模式下仅调用 `GetUserAccessToken` 获取 `openid`（同主体下自动含 `unionid`），**严禁调用 `GetUserInfo`**，否则必触发微信 `48001` 权限报错；
- **QQ 互联（`100048`）**：未在 QQ 互联后台审批通过 UnionID 的应用请求 `/oauth2.0/me?unionid=1` 会报 `100048`，SDK 必须自动无感降级重取纯 `openid` 并打印 `WARN` 日志；
- **微信小程序/小游戏首次无 `UnionID`**：全新用户首次静默 `wx.login()` 可能暂不返回 `unionid`，必须支持先按 `(provider, oauth_app_id, open_id)` 落库，后续拿到 `unionid` 时自动静默回填而不重复建号；
- **敏感会话凭证隔离**：微信小程序 `session_key` 与第三方 `AppSecret` 严禁下发给前端或明文打印到日志。

## 9. 跨文件裸字符串键与复制粘贴漂移陷阱（已由 `check-handler-conventions.go` 阻断）

- **反例（严禁）**：
  - 在不同包里手写字符串上下文键（曾发生商业化包手写 `"audit.target_id"` 而审计中间件读取 `"admin_audit_target_id"`，导致 15 个管理端写接口审计日志静默丢失 `target_id`）；
  - 各 Handler 复制粘贴手写 `strconv.Atoi(ctx.Param("id"))`、分页 `pageSize` 解析（有的超 100 退回 20，有的截断为 100）与错误码映射（曾漏掉 `ErrorUnavailable -> 503` 退化为 `500`）。
- **正例（强制）**：
  - 所有 `gin.Context` 键与 `context.WithValue` 键一律定义为唯一导出常量（如 `httpkit.AuditTargetIDKey`、`httpx.RequestIDKey`）；
  - Handler 统一复用 `httpx.ParsePathID` / `RequirePositivePathID` / `ParsePage`、`httpmw.RequireProductContext`、`admin/api/v1/httpkit`；缓存读穿统一走 `redisx.GetOrLoad`，Worker 遍历产品库统一走 `forEachReadyProductDB` / `runBatchLoop`。

## 10. 状态推进漏验 `RowsAffected` 与 `FOR UPDATE` 行锁后漏做二次查重

- **反例（严禁）**：
  - 执行 `UPDATE ... SET status = 3 WHERE id = ? AND status = 2` 后只判断 `err == nil`，不检查影响行数就直接触发后续退券/退积分/发通知；
  - 并发回调（如重复付款复制建单）在加锁前查了一次“流水号不存在”，随后 `SELECT ... FOR UPDATE` 锁住原单后直接 `INSERT`，导致两个并发回调先后拿锁撞上唯一索引触发 PostgreSQL `25P02` 事务中止。
- **正例（强制）**：
  - 状态机 `UPDATE` 必须校验影响行数（`affected == 1`）才视为本次成功推进状态；
  - 在获取锚点行 `FOR UPDATE` 行锁后，**必须在锁内二次按唯一幂等键/渠道流水号查重**。

## 11. 资金操作单阶段直写与入站 Webhook `200`/`500` 乱返陷阱

- **反例（严禁）**：
  - 调用支付宝/微信退款成功后再落库改状态（一旦网络超时或写库瞬间崩溃即造成账实不符且无法对账）；
  - 入站 Webhook 把“退款单/订单在本地不存在”返回 `500`（导致三方渠道持续重试数小时），或把“PostgreSQL 瞬时断连/锁超时”吞掉返回 `200`（导致渠道不再重推而永久丢单）。
- **正例（强制）**：
  - 严格执行两阶段状态机（先落“处理中” → 调三方 → 明确失败原子回退 / 未决交由 Worker 定时对账自愈），详见 `docs/rules/payment-and-ledger.md`；
  - 入站 Webhook 对幂等已完成或明确无此单据返回 `200` 止重试，对数据库/缓存等瞬时故障返回 `500` 触发渠道重试；同时强制核验时间戳（`±5m`）防重放与 `mchid`/`appid` 一致性。

## 12. 出站 Webhook SSRF / 30x 跳转与回跳 URL 协议注入

- **反例（严禁）**：业务子系统可配置的回调 URL 直接用默认 `http.Client` 请求（可被诱导跟随 `302` 探测内网 `127.0.0.1` 或云元数据 `169.254.169.254`）；收银台 `returnUrl` 未校验协议直接赋值给 `window.location.href`（可注入 `javascript:`）。
- **正例（强制）**：出站 Webhook 禁用 `30x` 重定向并在非 `dev` 环境的 `DialContext` 层拦截环回/私网/云元数据 IP；所有前端与网关回跳 URL 强制 `http://` 或 `https://` 白名单校验。

## 13. 前端产品切换状态陈旧、`ElMessageBox` 关闭误报错与双端克隆漂移（已由 `check-frontend-conventions.mjs` 阻断）

- **反例（严禁）**：
  - Admin 产品作用域页面/Tab 只在 `onMounted` 拉一次数据，未 `watch(() => productStore.currentProductKey)`，导致管理员切换右上角产品后界面仍展示并误改旧产品数据；
  - `ElMessageBox.confirm/prompt` 的 `catch (err)` 只判断了 `err !== 'cancel'`，漏判用户点右上角 `X` 或按 `ESC` 产生的 `err === 'close'`，把字符串 `'close'` 当接口错误弹给用户；
  - Web 端 PC 与 Mobile 复制两套页面逻辑，导致新加短信登录、滑块、刷新 Token 时 Mobile 端漏接。
- **正例（强制）**：
  - Admin 产品作用域模块必须 `watch` 监听 `currentProductKey` 自动重置页码并刷新；
  - 二次确认优先复用 `runWithConfirm` / `runWithPrompt`（或用 `isMessageBoxCancel(err)` 同时静默忽略 `'cancel'` 与 `'close'`）；
  - Web PC 与 Mobile 必须抽离共享业务 Composable（`useXxx.ts`），仅在模板布局与样式层分离。

## 14. Atlas 存量表新增唯一索引未做前置冲突检查

- **反例（严禁）**：直接在增量迁移 `.sql` 中对历史业务列执行 `CREATE UNIQUE INDEX`，一旦测试服或线上存量数据含历史重复行，迁移中途报错卡死。
- **正例（强制）**：所有表结构变更统一收口至 `server/migrations/{master,product}/`（禁用 Ent `Schema.Create`，产品库同步升级 `ProductSchemaVersion` 并运行 `atlas:hash`）；对存量表补唯一索引前，必须在迁移 SQL 中先清理/回填历史空值或用 `DO $$ ... $$` 前置冲突断言给出明确可读错误。

## 9. 应用容器镜像构建与 `429` 限流实现防呆

- **`worker` 与 `migrate` 镜像必须内置 `atlas` CLI**：不仅 `cmd/migrate`，常驻 `worker` 在后台异步建产品子库（`Provisioner`）时也会经 `pkg/atlasmigrate` 调用外部 `atlas` 可执行文件并向 `/tmp/atlas-migrations-*` 释放内嵌 SQL；构建 `worker` / `migrate` 镜像目标时必须拷入固定版本 `atlas` 二进制并确保 `/tmp` 可写，严禁遗漏导致线上建库失败。
- **应用镜像三大红线**：① 严禁在常驻服务（`api`/`admin`/`common`/`worker`）容器 `ENTRYPOINT`/`CMD` 中自动串联执行 `migrate` 或 `seed`；② 构建上下文根目录必须维护 `.dockerignore` 并强制排除 `config.yaml`、`*.pem`、`*.key`、`.env*`，严禁将真实配置与密钥打入镜像；③ 严禁在仓库编排 PostgreSQL/Redis/RabbitMQ 等基础设施 Compose 文件。
- **`429` 限流状态码与 Lua 兼容**：HTTP `429` 仅允许用于限流（`RATE_LIMITED`）与配额超限（`QUOTA_EXCEEDED`），禁止用 `403` 冒充限流，且触发时必须写入整型秒数 `Retry-After` 响应头；Redis 限流脚本必须封装在 `pkg/redisx` 内并遵守第 6 条（禁用 Redis 6+ 专有指令），异常时必须降级至有界本地限流器而非放行裸奔或返回 `500`。
