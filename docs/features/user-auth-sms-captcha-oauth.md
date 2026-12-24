# 用户认证全生态需求与架构规格（手机号短信 + 滑块人机验证 + 多平台第三方登录）

- **需求编号**：`SMS-PHONE-LOGIN-001`、`CAPTCHA-SLIDE-001`、`OAUTH-MULTI-PLATFORM-001`、`EMAIL-AUTH-001`
- **归属模块**：`server/pkg/{sms,email,captcha,oauthx,redisx}`、`server/data/{default,product}`、`server/services/{admin,api,worker}`、`frontend/apps/{admin,web}`
- **唯一契约**：`server/third_party/openapi/openapi.yaml`

---

## 一、已确认的业务决策总览（新会话严禁违背）

### 1.1 手机号验证码登录与统一幂等 `sms` 队列（`SMS-PHONE-LOGIN-001`）

1. **未注册手机号首次登录策略**：验证码核验通过后，若当前产品子库不存在该手机号用户，**自动注册建号并直接签发双 Token 登录**（无需后台开关控制，分布式锁双检 + 唯一约束冲突自愈回退查询，`register_way = 3`）。
2. **统一幂等短信发送（`POST /api/v1/sms/send`）**：
   - 核心必传：`phone`（中国大陆 `1[3-9]\d{9}`）、`scene`（`login` 登录 / `bind` 绑定手机号），可选 `idempotencyKey`；
   - 防刷与防爆破阈值（可配置）：6 位纯数字验证码、有效期 **5 分钟**、重发冷却 **60 秒**、单手机号单自然日上限 **20 条**、单验证码最多允许输错 **5 次**（达上限立即销毁防枚举）；
   - `bind` 场景前置校验当前用户已登录且目标手机号未被当前产品其他用户占用。
3. **独立 `sms` 队列异步发送**：
   - RabbitMQ 设立物理独立队列 `{prefix}.sms.worker`（路由键 `sms.message.send_requested`，配专属 `.retry` / `.dead`），Worker 支持 `-queue=sms` 独立进程消费或 `-queue=all` 合并消费，复用公共消费引擎与主库 `processed_messages` 幂等表；
   - 短信网关统一抽象为 `server/pkg/sms.Sender` 接口，当前默认启用 `LogSender`（不调外部云厂商接口，在 Worker 结构化日志 `sms.code.dispatched` 中打印验证码以便开发联调拿取，后续接入阿里云/火山/腾讯云短信仅需新增 `Sender` 实现）。

### 1.2 发短信前置滑动拼图人机验证（`CAPTCHA-SLIDE-001`）

1. **开源组件选型**：后端采用 `github.com/wenlng/go-captcha/v2/slide` + `go-captcha-assets` 服务端内存实时切图；Web 端采用 `go-captcha-vue@^2`。
2. **双阶段一次性原子票据闭环**：
   - `POST /api/v1/captcha/slide`：生成底图 + 滑块图 Base64 及 `captchaId`，真实 X/Y 坐标存入 Redis（TTL 2 分钟，绑定 `productId + deviceCode`）；
   - `POST /api/v1/captcha/slide/verify`：Lua `GET+DEL` **单次原子读取并立即销毁挑战坐标**（无论成功失败均不可二次试探），像素误差在 `±5px` 内签发一次性 `captchaTicket`（TTL 2 分钟，同样绑定 `productId + deviceCode`）；
   - `POST /api/v1/sms/send`：当 `captcha.enabled = true` 时强制消费 `captchaTicket`（缺失返 `400 CAPTCHA_REQUIRED`，无效/过期/跨设备重放返 `401 CAPTCHA_INVALID`）；**合法 `sysKey` 内部子系统调用自动豁免滑块校验**。

### 1.3 多平台第三方登录与全终端一步到位架构（`OAUTH-MULTI-PLATFORM-001`）

1. **全终端 `app_type` 一步到位（5 种标准枚举）**：
   - `1 = web`（PC 网站扫码）：**已实现**微信、QQ、抖音、快手；
   - `2 = mp`（微信公众号内 H5 网页授权）：**已实现**微信公众号（支持 `snsapi_userinfo` 弹窗与 `snsapi_base` 静默两种模式）；
   - `3 = native`（原生移动 App OpenSDK）：**表结构与枚举已预留**；
   - `4 = miniapp`（小程序）：**已实现**微信小程序（`wx.login` → `Code2Session`），预留抖音/快手/QQ 小程序；
   - `5 = minigame`（小游戏）：**表结构与枚举已预留**。
2. **全局配置池三级模型（主库 `project_master`）**：
   - **开放平台主体 `oauth_subjects`**：支持全平台（不写死排除快手，兼容未来快手小程序/小游戏同主体 `union_id`）。`oauth_apps.subject_id` 为**可选可空**：多端互通时绑定同一 `subject_id`，单应用独立跑（如快手单网站扫码）可不绑主体；
   - **全局应用账号池 `oauth_apps`**：采用 **「核心检索骨架列（`provider, app_type, subject_id, name, app_id, status`）+ `config (jsonb)` 平台差异化配置」**。`AppSecret` 经 AES-256-GCM 加密为 `secretCipher` 入库，对外仅展示 `secretMasked`（如 `****9f2a`），编辑时留空保持原密文不变；`config` JSONB 同时容纳 `redirectUri`（支持 `{product_key}` 占位，小程序免填）、`mpAuthScope`、QQ `unionIdEnabled` 及未来 Apple 登录 `extra` 扩展字段；
   - **产品级选用映射 `product_oauth_apps`**：唯一键采用 **`UNIQUE(product_id, oauth_app_id)` + `is_default`**（不锁死单产品同形态只能挂 1 个应用），**原生支持同一产品关联多个微信公众号或多个矩阵微信小程序**！前端不传 `appId` 时自动命中该形态 `is_default = true` 的默认主应用；显式传第三方 `appId` 时精准选路对应公众号/小程序配置。后台保存时强制校验：**同一产品在同一平台下启用的所有有主体应用必须归属同一 `subject_id`**。
3. **产品子库 `user_oauth_bindings` 两级寻址、首次无 `UnionID` 自动回填与多端独立保留 `open_id`**：
   - 清理原 `users` 表冗余的 `unionid`、`qq_id` 列（`premigrate.go` 无损迁移存量数据后 `DROP COLUMN`，Schema 版本升至 `2026.12.v6`）；
   - 唯一索引：`UNIQUE(provider, oauth_app_id, open_id)` + `UNIQUE(user_id, provider, oauth_app_id)`；
   - **不做跨主体兼容**（产品选定主体后固定）。同一自然人在同主体下的微信 PC、多个微信公众号 H5、多个微信小程序登录时，**既通过 `(provider, subject_id, union_id)` 自动归并为同一个 `user_id`，又各自独立保留每一端的 `open_id`**（保障后续公众号模板消息、公众号 JSAPI 支付、小程序支付与订阅消息均能取到对应 `open_id`）；
   - **两级寻址与自愈**：
     1. 先查 `(provider, oauth_app_id, open_id)`：命中直接登录；若老记录 `union_id` 为空而本次拿到了 `union_id`（如全新用户首次小程序静默登录未返 `union_id`，或 QQ 初期报 `100048` 降级后开通了 `UnionID`），**自动静默回填 `union_id` 与 `subject_id`**，绝不重复建号；
     2. 未命中且 `subject_id > 0 && union_id != ""`：按 `(provider, subject_id, union_id)` 查同主体已有用户，命中则同事务自动补写当前端绑定行并登录原账号；
     3. 均未命中：未登录态自动创建新用户并写入对应 `register_way`（`4=微信网页, 6=QQ, 7=抖音, 8=快手, 9=微信小程序, 10=微信公众号H5`）。
4. **SDK 封装与安全红线**：
   - 微信：基于 `github.com/silenceper/wechat/v2`（公众号 H5 `snsapi_base` 静默模式下跳过 `GetUserInfo` 防止微信 `48001` 报错；小程序 `session_key` 仅在后端 Redis 密文短期缓存，**严禁下发前端**）；
   - QQ：基于 `golang.org/x/oauth2`，调 `/oauth2.0/me?unionid=1` 遇 `100048` 未开通 UnionID 时自动无感降级重取 `openid` 并记 `WARN` 日志；
   - 抖音：基于字节官方 `github.com/bytedance/douyin-openapi-sdk-go`；
   - 快手：基于 `golang.org/x/oauth2`（`ua=pc`）；
   - Redis Lua 脚本严禁使用 `GETDEL` / `KEEPTTL` 等 Redis 6+ 专有指令，确保全版本兼容。
5. **账号绑定冲突拦截与解绑防死号安全锁**：
   - 已登录态绑定时：若目标第三方账号已绑其他 `user_id`，返回 `409 OAUTH_ACCOUNT_ALREADY_BOUND`（严禁静默吞并他号）；若当前用户同平台已绑其他不同自然人身份，返回 `409 OAUTH_PROVIDER_ALREADY_BOUND`；
   - 已登录态解绑时：同事务加行锁校验用户除待解绑平台外**至少仍保留 1 种有效登录方式**（已设密码 / 已绑手机号 / 仍有其他平台绑定），否则返回 `409 CANNOT_UNBIND_LAST_AUTH`；
   - 用户注销时：同事务将 `user_oauth_bindings` 快照写入 `user_operation_logs` 备份并物理删除绑定行释放唯一键。

### 1.4 邮箱验证码登录（未注册自动建号）与个人中心邮箱绑定/换绑（`EMAIL-AUTH-001`）

1. **完全镜像手机号的无密码自动注册直登（`POST /api/v1/users/login/email`）**：
   - 所有入口统一对邮箱执行 `TrimSpace + ToLower` 小写归一化，杜绝大小写绕过防刷或重复建号；
   - 未注册邮箱首次验证码核验通过后，在分布式锁双检 + 外层冲突自愈机制下自动创建账号（`register_way = 5`，随机占位用户名 `e_<12位>`）并直接签发双 Token 登录，无需密码与后台开关。
2. **统一幂等邮件队列发送（`POST /api/v1/email/send`）**：
   - 场景枚举：`login`（登录/自动注册）、`bind`（已登录用户绑定/换绑邮箱，`bind` 场景校验登录态且新邮箱未被其他账号占用）；
   - 前置强制消费滑动拼图一次性票据 `captchaTicket`（合法 `sysKey` 内部调用豁免）；
   - 默认参数：6 位数字码、**10 分钟有效期**、**60 秒冷却**、5 次输错销毁、单产品单邮箱自然日上限 **20 封**；
   - 独立 RabbitMQ 队列 `{prefix}.email.worker`（绑定 `email.#`，专属 `.retry`/`.dead`），Worker 支持 `-queue=email` 或 `-queue=all` 消费；`pkg/email.Sender` 默认 `LogSender` 通过结构化日志 `email.code.dispatched` 输出验证码便于联调拿取。
3. **个人中心邮箱绑定/换绑（`POST /api/v1/users/me/email/bind`，强制 `requireAuth`）**：
   - 支持首次绑定与直接覆盖换绑（验证新邮箱 `bind` 验证码，单事务 `FOR UPDATE` 锁定当前用户行更新 `users.email` 并记录 `UserOpBindEmail = 5` 的 `before/after` 操作审计日志）；
   - 联动第三方 OAuth 解绑防死号校验：已绑定邮箱的账号同样计入有效登录凭证。

### 1.5 OAuth 绑定瘦身、纯对象 Key 头像 + 多云对象存储与 `url_vars` 变量化（`STORAGE-OAUTH-URLVARS-001`）

1. **`user_oauth_bindings` 瘦身与个人信息收敛**：
   - 删除 `user_oauth_bindings.avatar` 列，保留 `nickname` 仅用于首次绑定/建号写入及后续静默刷新（`ProductSchemaVersion = "2026.12.v7"`）；
   - **任何对外接口均严禁返回第三方昵称与头像**（`UserOAuthBindingItem` 仅返回 `provider/providerCode/providerLabel/appTypes/boundAt`）；所有用户资料统一只展示 `users` 表字段，第三方首次建号时 `users.avatar` 置空 `""`。
2. **纯对象 Key 头像 + 多云对象存储（`server/pkg/storage/`）**：
   - `users.avatar` 强制经 `ValidateAvatarKey` 校验，只存相对对象 Key（如 `avatars/<productKey>/<userId>/<date>_<uid>.png`），禁止存完整 URL 或路径穿越；
   - 配置层采用**一级云厂商节点 `aliyun`（分离独立 `oss` 与 `cdn` 子块）**并对称预留 `volcengine`（字节火山引擎 `tos` 与 `cdn`），外加厂商无关 `storage` 策略段（`enabled`/`provider`/`cdn_provider`/`sign_expire`/`max_upload_size`）；
   - 业务层仅依赖 `storage.Storage` 窄接口（首期实现阿里云 OSS Go SDK v2 与 `NoopStorage`，预留字节 TOS 驱动槽位）；新增 `POST /api/v1/storage/upload-sign`（需登录）签发限时 PUT 直传签名，并在 `GET /api/v1/auth/config` 透出 `cdnBaseUrl` 供前端拼接展示。
3. **授权回调 URL 统一走 `url_vars` 变量替换**：
   - 配置文件顶层新增 `url_vars: {}` 字典，OAuth 回调地址支持 `{变量名}`（从 `url_vars` 读取）与 `{product_key}` 组合（如 `{web_url}/oauth/{product_key}/callback`），存在未配置变量时明确拦截报错。

---

## 二、核心接口清单（与 `openapi.yaml` 严格对齐）

### 2.1 管理端接口（`services/admin`）

| 方法与路径 | 权限码 | 说明 |
| :--- | :--- | :--- |
| `GET / POST /admin/v1/oauth-subjects` | `system.oauth-app.read / create` | 查询/新增开放平台开发者主体 |
| `PATCH / DELETE /admin/v1/oauth-subjects/{id}` | `system.oauth-app.update / delete` | 编辑/删除主体（有应用关联时 `409 OAUTH_SUBJECT_IN_USE` 禁删） |
| `GET / POST /admin/v1/oauth-apps` | `system.oauth-app.read / create` | 查询/新增全局应用账号池（`AppSecret` 加密落库） |
| `PATCH / DELETE /admin/v1/oauth-apps/{id}` | `system.oauth-app.update / delete` | 编辑/删除应用账号（有产品选用时 `409 OAUTH_APP_IN_USE` 禁删） |
| `GET /admin/v1/oauth-apps/options` | `product.setting.read` | 获取全部启用主体与应用下拉选项 |
| `GET / PATCH /admin/v1/product-settings/oauth` | `product.setting.read / update` | 查看/保存当前 `X-Product-Key` 产品的第三方登录选用列表 |

### 2.2 用户端公开认证接口（`services/api`，免登录）

| 方法与路径 | 说明 |
| :--- | :--- |
| `GET /api/v1/auth/config` | 返回密码注册/登录开关及 `webOAuthProviders`、`mpOAuthProviders`、`miniAppOAuthProviders` |
| `POST /api/v1/captcha/slide` | 生成滑动拼图底图与滑块挑战 |
| `POST /api/v1/captcha/slide/verify` | 原子核验拼图坐标并签发一次性 `captchaTicket` |
| `POST /api/v1/sms/send` | 校验 `captchaTicket`（`sysKey` 豁免）并幂等投递 `sms` 队列 |
| `POST /api/v1/users/login/phone` | 核验短信验证码登录（未注册自动建号） |
| `POST /api/v1/email/send` | 校验 `captchaTicket`（`sysKey` 豁免）并幂等投递独立 `email` 队列 |
| `POST /api/v1/users/login/email` | 核验邮箱验证码登录（未注册自动建号，小写归一化） |
| `POST /api/v1/auth/oauth/authorize` | 生成 PC 扫码（`web`）或微信公众号 H5（`mp`，支持传 `appId` 与 `scope`）授权 URL 与一次性 `state` |
| `POST /api/v1/auth/oauth/callback` | 消费 `state` 换票完成网页扫码/公众号 H5 登录并签发双 Token |
| `POST /api/v1/auth/oauth/miniapp/login` | 微信小程序 `code`（支持可选 `appId`）直登并签发双 Token |

### 2.3 用户端个人中心绑定接口（`services/api`，强制 `requireAuth`）

| 方法与路径 | 说明 |
| :--- | :--- |
| `GET /api/v1/users/me/oauth-bindings` | 按平台聚合查询已绑定第三方身份与已覆盖终端（`["web","mp","miniapp"]`） |
| `POST /api/v1/users/me/oauth-bindings/authorize` | 已登录用户发起 PC 扫码或公众号 H5 绑定 |
| `POST /api/v1/users/me/oauth-bindings/callback` | 完成网页扫码/公众号 H5 绑定回调 |
| `POST /api/v1/users/me/oauth-bindings/miniapp` | 已登录用户在微信小程序内绑定微信账号 |
| `POST /api/v1/users/me/oauth-bindings/unbind` | 解绑指定平台账号（含 `CANNOT_UNBIND_LAST_AUTH` 防死号保护） |
| `POST /api/v1/users/me/email/bind` | 核验 `bind` 邮箱验证码完成首次绑定或覆盖换绑（记 `UserOpBindEmail` 审计日志） |
