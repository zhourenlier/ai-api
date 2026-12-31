# 项目全局目录架构与核心文件索引（AI 快速导航）

> **维护红线（必读）**：本文件是 AI 与开发者快速理解仓库全局结构的**唯一目录地图**。  
> 凡涉及以下变更，**必须在同一提交中同步更新本文件**：
> 1. 新增、删除、重命名或移动顶层目录、子包、服务、CLI 工具或前端模块；
> 2. 新增/调整数据库表（主库或产品子库）、共享常量模型（`server/model/`）、RabbitMQ 队列/事件类型或定时清理任务；
> 3. 修改分层依赖边界、核心中间件顺序、OpenAPI 契约位置或校验门禁脚本。

---

## 1. 仓库顶层结构

| 路径 | 职责说明 |
| --- | --- |
| `AGENTS.md` | AI 开发强制约束总纲（高密度红线摘要，指向 OPS 与专项规则） |
| `OPS_DEVELOPMENT_RULES.md` | 工程开发规范、阶段门禁与架构/基础设施细则真源 |
| `Taskfile.yml` & `scripts/` | 统一任务入口（`task validate`；未安装 `task` 的 Windows/跨平台环境直接运行等效 `node scripts/validate.mjs` 或 `scripts/validate.ps1`） |
| `docs/` | 跨前后端全局文档（本架构地图、需求基线、踩坑防呆库 `AI_PITFALLS.md`、专项领域规则 `docs/rules/`、接口、实施、测试与唯一更新日志 `CHANGELOG.md`） |
| `docs/features/` | **重要功能性需求本地归档中心**（`README.md` 为 AI 新会话必读索引，各业务域持久化规格文档如 `user-auth-sms-captcha-oauth.md`） |
| `server/` | Go 后端 Monorepo（4 个常驻服务 + 5 个 CLI + 双库数据层 + 公共包 + 全量门禁/测试） |
| `frontend/` | Vue 3 + TypeScript 双应用物理隔离前端（`apps/admin` 管理后台、`apps/web` 用户端） |

---

## 2. 运行形态与核心技术架构

- **4 个常驻后端进程**：
  - `admin`（默认 `:8001`）：平台管理后台 API（RBAC、管理员/组、审计日志、产品管理、维护通知、全局支付账号池、产品用户管理、推广渠道与统计查询）。
  - `api`（默认 `:8000`）：C 端业务 API（用户注册/登录/个人资料、套餐优惠券订单、统一收银台查单与全渠道支付拉起、推广渠道闭环事件异步上报、批量只读查询）。
  - `common`（默认 `:8002`）：跨产品公共支付页（Go `embed.FS` 轻量模板 `GET /pay/:product_key/:order_no`）与第三方异步 Webhook 网关（`POST /webhooks/:provider/notify/:account_code`、`refund-notify` 及预留 OAuth 回跳桥）。
  - `worker`：公用多队列消费引擎（`-queue=platform|product|sms|email|points|all` 或逗号组合）+ Outbox 补发（`Relay`）+ 公共串行定时清理（`PurgeScheduler`，含按月/按年分区预建与临时积分每日到期归零）+ 订单履约/回调/三方退款/滞留积分单自愈（`orderReconciler`）。
- **5 个运维与调试 CLI**：
  - `server/cmd/migrate`：受控显式迁移主库（`--scope=master`）与产品子库（`--scope=products` / `all`）。
  - `server/cmd/seed`：幂等同步 RBAC 权限目录、根超级管理员及开发环境默认 `test` 产品（支持 `--root-only`）。
  - `server/cmd/outbox`：Outbox 状态统计（`stats`）与死信手工重投（`requeue`）。
  - `server/cmd/cryptokey`：生成传输层混合加密使用的 RSA-2048 私钥 PEM 文件。
  - `server/cmd/syskey`：非生产环境本地生成 `Authorization: sysKey <JWT>` 联调令牌。
- **基础设施**：
  - **PostgreSQL（双库架构）**：唯一主库（平台管理 + 产品元数据 + 维护通知 + Outbox）+ 每产品独立子库（由 `ProductDBManager` 按整数 `productId` 复用连接池）。
  - **Redis（统一经 `pkg/redisx`）**：高频查询缓存与分布式锁（读异常自动降级回源数据库；事件 UV 统计走数据库行锁，不强依赖 Redis）。
  - **RabbitMQ + 延迟交换机 + Outbox 兜底**：
    - 常规交换机 `{prefix}.events`（`topic`）+ 延迟交换机 `{prefix}.events.delayed`（`x-delayed-message` / `x-delayed-type: topic`）。
    - 五共用工作队列：`{prefix}.platform.worker`、`{prefix}.product.worker`、`{prefix}.sms.worker`、`{prefix}.email.worker`、`{prefix}.points.worker`（绑定 `points.shared.#`），各自配备独立 `.retry`（TTL 队列；其中 `sms` 额外幂等声明 `.retry.2` 30s 与 `.retry.3` 60s 构成阶梯退避）与 `.dead`（DLQ）。
    - 发布或重试投递失败自动写入主库 `outbox_events` 表，由 Worker `Relay` 指数退避补发。

### 分层依赖铁律（由 `check-import-boundaries.go` 自动阻断）

```text
cmd → internal/server → api/router → api/v1 → internal/biz → internal/repository → data / pkg
                                                                                      ↓
                                                                          server/model（零依赖底座）
```

- `server/model`：仅允许依赖 Go 标准库，所有层均可导入。
- `server/pkg`（含 `server/pkg/httpmw`）：禁止依赖 `data/*`、Ent 或任何业务服务。
- `server/services/worker/{consumer,relay,purge}`：禁止直接依赖 `data/*` 或 Ent，所有持久化通过 `internal/worker/adapter_*.go` 经窄接口注入。
- `frontend/apps/admin` 与 `frontend/apps/web`：完全物理隔离，严禁跨应用导入或手写 `fetch`/`axios`，只能调用各自私有的 `@project/api-client`。

---

## 3. 后端目录与核心文件索引（`server/`）

### 3.1 零依赖共享常量与枚举真源（`server/model/`）

| 文件 | 对应数据表 / 领域 | 核心内容 |
| --- | --- | --- |
| `server/model/admin.go` | `admins` | `AdminStatus*`（`0=停用, 1=启用, 2=已删除`）及校验/中英文映射 |
| `server/model/user.go` & `user_rules.go` & `user_log.go` & `user_session.go` & `product_setting.go` & `sms.go` & `sms_log.go` & `email.go` & `oauth.go` | `users` / `settings` / `user_sessions` / `user_operation_logs` / `sms_send_logs` / `user_oauth_bindings` / `oauth_*` | `UserStatus*`、`UserRegisterWay*`（含手机号/邮箱/微信/QQ/抖音/快手/小程序/公众号H5）、`UserOp*`（含绑定邮箱与绑定/解绑第三方）、`SessionRevokeReason*`、`AuthSetting`/`SMSSetting`、`SmsScene*`、`SMSSendStatus*`/`SMSSendLogRecord`、`EmailScene*`、`OAuthProvider*`/`OAuthAppType*`/`OAuthAppConfig` |
| `server/model/product.go` | `products` | `ProductStatus*`（`0=停用, 1=待建库, 2=建库中, 3=已就绪, 4=失败`）、`ProductQueueMode*`、`ProductSchemaVersion = "20261230000002"` |
| `server/model/point.go` | `user_points` / `user_point_ops` / `user_point_logs` | `PointAmount`（`BIGINT × 100` 兼容 2 位小数零浮点误差）、永久单行/活动单行封顶续期/临时多批及 FEFO 扣退规则 |
| `server/model/payment_account.go` | `payment_accounts` | `PaymentAccountStatus*`、`PaymentSignMode*`、`PaymentAccountConfig`（支付宝双模式与微信一商户多 AppID）、`PayTradeType*` |
| `server/model/plan.go` & `coupon.go` & `membership.go` & `order.go` | `plans` / `coupons` / `user_memberships` / `orders` 等 | `PlanType*`、`allow_custom_price`、优惠券范围与折扣计算、会员永久/定期双态与 `1~4` 数字版本重算引擎、订单/退款/回调枚举与 16KB `params` 合并护栏 |
| `server/model/maintenance_notice.go` | `maintenance_notices` | `MaintenanceStatus*`（`0=关闭, 1=维护中`）及校验/映射 |
| `server/model/outbox_event.go` | `outbox_events` | `OutboxStatus*`（`1=待补发, 2=已发送, 3=死信`）、`OutboxSource*` |
| `server/model/source_event.go` | `sources` / `source_event_logs` / `source_daily_stats` | `DefaultSourceName = "default"`、`SourceEvent*`（`1~10`含`6=online, 8=order, 9=buy`）、`DeviceOs*`（`0~6`）及解析/映射 |
| `server/model/audit_log.go` | `admin_*_logs` | 审计与登录日志事件/结果常量 |

### 3.2 配置层（`server/conf/` & `server/deploy/configs/`）

| 文件 | 核心职责 |
| --- | --- |
| `server/conf/config.go` & `security_config.go` & `sms_config.go` & `email_config.go` & `captcha_config.go` & `oauth_config.go` & `cloud_storage_config.go` & `url_vars.go` | 全局配置结构体加载（Server、Master DB、Redis、RabbitMQ、InternalAuth、Crypto、Analytics、SMS、Email、Captcha、OAuth、`url_vars`、`storage`、`aliyun.{oss,cdn}`、预留 `volcengine.{tos,cdn}`、Worker Housekeeping）及 URL 变量模板解析 |
| `server/conf/product_config.go` | 多产品子库路由配置解析（`data.product.default` 与按 `product_key` 覆盖的 `overrides`） |
| `server/deploy/configs/config.example.yaml` | 标准配置模板（真实 `config.yaml` 已被 gitignore，严禁提交） |

### 3.3 数据访问层（`server/data/`）

| 目录 / 文件 | 核心职责 |
| --- | --- |
| `server/atlas.hcl` & `server/migrations/{master,product}/` | **Atlas 版本化 SQL 迁移真相源**：内嵌主库（15 表，含 `processed_messages` 保留期索引）与产品子库（23 固定表 + `user_point_logs_<YYYY>` 按年独立物理分表；其中 `source_event_logs`、`user_operation_logs`、`sms_send_logs` 按月范围分区，`user_points`、`user_coupons` 各按 `user_id` Hash 20 分区）的 `.sql` 与 `atlas.sum` 校验和 |
| `server/data/default/ent/schema/` | **主库 13 张 Ent Schema**（仅作 CRUD 查询模型）：`admin`、`admin_group`、`admin_session`、`permission`、`admin_login_log`、`admin_operation_log`、`product`、`maintenance_notice`、`outbox_event`、`processed_message`、`oauth_subject`、`oauth_app`、`product_oauth_app` |
| `server/data/default/data.go` | 主库连接池初始化与受控 `Migrate()`（经 `pkg/atlasmigrate` 调用 `atlas CLI` 执行版本化 SQL 迁移） |
| `server/data/default/*.go` & `operate/*.go` | 主库单表 DAO 与跨表事务操作（如管理员/组原子写、单产品维护通知互斥开启、第三方主体/账号池/产品映射、30 天消费幂等清理） |
| `server/data/product/ent/schema/` | **产品子库 23 张固定表 Ent Schema**（仅作 CRUD 查询模型）：基础 11 表（`user`、`user_oauth_binding`、`setting`、`user_session`、`user_operation_log`、`sms_send_log`、`source`、`source_event_log`、`source_daily_stat`、`processed_message`、`plan` 含 `allow_custom_price`）+ 商业化 12 表（`coupon`、`user_coupon`、`coupon_usage`、`user_membership`、`membership_grant`、`temp_order`、`order`、`order_extra`、`order_refund`、`order_callback`、`user_point`、`user_point_op`；另由 `data/product/point` 动态管理按年独立物理表 `user_point_logs_<YYYY>`） |
| `server/data/product/{coupon,membership,order,point}/` | 产品子库商业化四大数据访问子包（优惠券、会员授权、订单/归因/退款/回调、会员积分批次/幂等操作/按年分区流水 DAO） |
| `server/data/product/manager.go` | `ProductDBManager`：按整数 `productId` 复用连接池、有界 LRU 与延迟关闭宽限期、跨进程停用感知 |
| `server/data/product/provisioner.go` & `partitions.go` | 受控建库与 Atlas 版本化表结构升级、按月分区自动预建与过期整月分区 `DETACH CONCURRENTLY + DROP`、幂等初始化 `default` 渠道与默认 `auth` 设置 |
| `server/data/product/*.go` | 产品子库各表 DAO 与同事务写方法（`user.go`、`user_write_tx.go`、`setting.go`、`user_session.go`、`user_session_tx.go`、`user_operation_log.go`、`errors.go`、`source.go`、`source_event_log.go`、`source_daily_stat.go`、`processed_message.go`） |
| `server/data/bridge/` | 桥接层：把 `data/default` 与 `data/product` 适配为 `pkg/messaging`、`services/common` 所需的窄接口 |

### 3.4 公共基础设施包（`server/pkg/`）

| 目录 / 核心文件 | 核心职责 |
| --- | --- |
| `server/pkg/app/http.go` | HTTP 服务生命周期、`RunWithSignal` 信号启动与优雅停机封装 |
| `server/pkg/atlasmigrate/` | 基于官方 `atlasexec` SDK 的外部 `atlas CLI` 受控迁移执行器（释放内嵌 `server/migrations` 并执行 `atlas migrate apply`） |
| `server/pkg/auth/jwt.go` & `refresh_token.go` | Admin JWT 与 Client `UserClaims`（携带 `uid`/`pid`/`sid`/`gen`/`dc`）签发验签，及 `<sid>.<secret>` 刷新凭证生成、解析与 SHA-256 摘要 |
| `server/pkg/storage/` | 多云对象存储统一接口 `Storage`（阿里云 OSS SDK v2 驱动、预留字节火山 TOS 槽位、`NoopStorage` 降级驱动与统一 `BuildObjectKey`） |
| `server/pkg/internalauth/` | 内部子系统 `sysKey` 短时效 HS256 JWT 签发/验签、IP/CIDR 白名单与禁止路由黑名单匹配 |
| `server/pkg/cryptox/` | 客户端传输层混合加解密（`RSA-OAEP-2048 + AES-256-GCM`）与请求/响应信封编解码 |
| `server/pkg/httpx/` | 统一响应信封 `{ code, message, data, requestId }`、状态码映射（含 `429 TooManyRequests` + `Retry-After`）、纯 HTTP 参数/分页绑定（`bind.go`）与 Batch 子请求上下文 |
| `server/pkg/logging/logging.go` | 结构化 `slog` 日志配置与脱敏 |
| `server/pkg/messaging/` | RabbitMQ 拓扑（`topology.go`）、路由键（`routing.go`）、8 通道 Confirm 池与延迟交换机发布（`transport.go`）、统一发布与 Outbox 兜底（`publisher.go`）、事件信封（`event.go`） |
| `server/pkg/observability/` | 基于 `prometheus/client_golang` 的独立 Registry 指标引擎（Go/Process/DBStats/HTTP 黄金指标/45 项业务 Counter/Gauge）、独立内网 IP 白名单 `/metrics` 服务器（`metrics_server.go`）与 W3C `traceparent` 全链路追踪（`trace.go`） |
| `server/pkg/alert/` | 企业微信群机器人 Markdown 告警发送器（`wecom_sender.go`，URL `key` 脱敏）、日志桩（`log_sender.go`）与静默窗口去重调度器（`dispatcher.go`） |
| `server/pkg/redisx/` & `keys/` | Redis 客户端、带降级回源的缓存辅助、Lua 分布式锁、Redis 5.x 兼容原子限流器与 16 分片有界 LRU 降级（`ratelimit.go` / `ratelimit_local.go`）、管理员安全存储（登录锁定/2FA 挑战与防重放 `admin_security_store.go`）、短信/拼图/第三方登录状态原子存储及按业务域集中的 Key 构造器（含 PII 摘要 `keys/ratelimit.go`） |
| `server/pkg/totp/` | 零外部依赖 RFC 6238 TOTP 谷歌验证器动态码生成/核验与 `AES-256-GCM` 密钥加解密 |
| `server/pkg/sms/` | 统一短信通道发送接口 `Sender`、错误分级与脱敏器、日志桩 `LogSender` 以及零新增 SDK 的阿里云 `ACS3-HMAC-SHA256`（`AliyunSender`）与腾讯云 `TC3-HMAC-SHA256`（`TencentSender`）原生驱动 |
| `server/pkg/email/` | 统一邮件通道发送接口 `Sender` 与默认日志桩实现 `LogSender`（结构化日志 `email.code.dispatched` 输出验证码，预留对接 SMTP/云邮件网关） |
| `server/pkg/captcha/` | 基于开源 `go-captcha/v2/slide` + `go-captcha-assets` 封装的滑动拼图生成器与像素容差核验器 |
| `server/pkg/oauthx/` | 统一第三方登录 SDK 适配引擎与 AES-256-GCM 密钥加解密（微信 PC 扫码/公众号 H5/微信小程序、QQ 含 `100048` 降级、抖音官方 SDK、快手） |
| `server/pkg/webhook/` | 带 5 秒超时、HMAC-SHA256 签名与防假 200 响应验真的外部异步 HTTP 回调发信器 |
| `server/pkg/httpmw/` | 跨 HTTP 服务（`admin`、`api`、`common`）共享的中间件库（`ResolveProduct`、`CheckProductMaintenance`、`OptionalUserAuth` 含零 IO `InternalOnlyHandler`、`RequireUserAuth`、`RateLimit`、`CryptoTransport`、`ResolveDevice`、`Health`、`batch/`） |
| `server/pkg/paygateway/` & `alipay/` & `wechat/` | 统一多渠道支付/退款策略接口（下单/验签/查单/关单/退款/退款查单）、AES-256-GCM 凭证加解密、免登 `PayToken` 与 OAuth `state` 编解码、支付宝双签名 4 端驱动与微信 APIv3 公钥/证书双模式 5 端驱动 |

### 3.5 跨服务 HTTP 公共中间件明细（`server/pkg/httpmw/`）

| 文件 | 核心职责 |
| --- | --- |
| `product_context.go` | `ResolveProduct`：校验 `X-Product-Key` → 整数 `productId`（优先 Redis 共享缓存，降级本地有界缓存） |
| `maintenance.go` | `CheckProductMaintenance`：单产品维护开启时返回 `503 SERVICE_MAINTENANCE` 且不连产品库 |
| `user_auth.go` & `internal_auth.go` | `InternalOnlyHandler`（公开路由零 IO 忽略 Bearer、仅验 `sysKey` 黑名单与免加密）、`OptionalUserAuth`（Bearer 在线态 + `sysKey` 校验）与 `RequireUserAuth`（强制登录） |
| `crypto_middleware.go` | `CryptoTransport`：按全局配置透明解密客户端请求并加密响应 `data`（必登组置于 `RequireUserAuth` 之后防未授权大包体解密消耗） |
| `device_context.go` | `ResolveDevice`：强制校验 `X-Device-Code`（有效 Token 覆盖之）并无阻塞解析 `X-Device-Os` |
| `middleware.go` & `health.go` | RequestID、访问日志、CORS、Recover 与健康检查 |
| `batch/` | 管理端与用户端通用的 `/batch/query` 并发子请求执行器（防递归、锁 `X-Product-Key`、复用已验权 Principal） |

### 3.6 四个常驻业务服务（`server/services/`）

| 服务 | 核心入口与目录 | 核心职责 |
| --- | --- | --- |
| **Admin** | `services/admin/cmd/server/{main.go,wire.go}`<br>`services/admin/api/{router.go,v1/*.go,v1/httpkit/}`<br>`services/admin/internal/{biz,repository,server}/`<br>`services/admin/model/*.go` | 路由按 `Public / PlatformAuth / ProductScopedAuth` 三层组织（写操作统一经 `auditAuth` 绑定唯一权限码，共享 `v1/httpkit` 审计键与领域错误映射）；承载后台 RBAC、管理员/组、审计日志、产品与维护通知、全局 OAuth/支付账号池、产品用户/设置、渠道统计及套餐/优惠券/会员/订单管理 |
| **API** | `services/api/cmd/server/{main.go,wire.go}`<br>`services/api/api/{router.go,v1/*.go}`<br>`services/api/internal/{biz,repository,server}/`<br>`services/api/model/*.go` | 路由按 `SystemPublic / Public / OptionalAuth / RequiredAuth` 四层授权边界组织；承载用户注册/多方式登录/双 Token、滑块与短信/邮件队列验证码、个人资料与第三方绑定、套餐/领券/会员查询、统一收银台全渠道支付与渠道事件上报 |
| **Common** | `services/common/cmd/server/{main.go,wire.go}`<br>`services/common/api/{router.go,v1/*.go}`<br>`services/common/internal/{biz,repository,server}/`<br>`services/common/templates/` | 路由按 `Health / PublicPage / Webhook` 三类无会话外部信任边界组织；承载跨产品轻量公共支付页（`GET /pay/:product_key/:order_no`）、OAuth 静默回跳桥（`GET /oauth/:provider/callback`）与第三方支付/退款异步签名回调网关 |
| **Worker** | `services/worker/cmd/worker/{main.go,wire.go}`<br>`services/worker/consumer/`（通用引擎）<br>`services/worker/consumer/handlers/`（单事件单文件）<br>`services/worker/relay/relay.go`（Outbox 补发）<br>`services/worker/purge/`（串行清理调度器）<br>`services/worker/internal/worker/`（装配与单领域适配器） | 消费建库、用户注册、渠道事件 PV/UV、独立短信/邮件发送及订单支付/退款/外部回调队列；Relay 指数退避补发主库 Outbox；PurgeScheduler 串行定时清理与分区维护；`orderReconciler` 定时对账自愈 |

### 3.7 契约、测试与门禁（`server/third_party/` & `server/tests/`）

| 路径 | 核心职责 |
| --- | --- |
| `server/third_party/openapi/openapi.yaml` | **唯一 API 契约真源**（Admin + API 全部接口、Header 与整型状态/事件枚举） |
| `server/tests/unit/` | 后端集中单元测试（跨服务与公共能力按单领域拆分；各服务内测可集中放在 `server/services/<service>/tests/`，业务源码目录严禁散落 `*_test.go`） |
| `server/tests/contract/` | OpenAPI 与路由/错误信封契约测试 |
| `server/docs/adr/` | 架构决策记录（ADR `0001~0008`：分层与消息、双库隔离、Outbox、分析 UV 时区、Atlas 版本化迁移、Redis 限流与 `429`、可观测与企微告警、应用容器镜像构建规范） |
| `server/tests/validation/` | 全量自动门禁脚本（Go 格式、Ent 校验、PostgreSQL 与外部托管基础设施/容器镜像安全校验、导入与集中测试边界、全仓中文注释、Go 代码规模精准目录 20 文件与 `router*.go` 豁免、上下文键常量化与多 `router*.go` Handler/路由约定 `check-handler-conventions.go`、OpenAPI 契约支持通用 `:param` 与 `/open/v1`、Wire 校验、密钥扫描、核心目录 README 精准豁免、CHANGELOG、流程日志与性能文档、前端规模门禁含 SDK `types` 豁免、前端交互与产品作用域刷新约定 `check-frontend-conventions.mjs`） |

---

## 4. 前端目录与核心文件索引（`frontend/`）

### 4.1 管理后台（`frontend/apps/admin/`）

| 路径 | 核心职责 |
| --- | --- |
| `packages/api-client/` | Admin 私有模块化 SDK（`modules/{system,product,product-user,analytics,plan,coupon,membership,order,point,oauth,payment-account,crypto}` + `enums/` + `generated.ts`，零框架依赖，经 `check-sdk.mjs` 守卫） |
| `src/shared/status.ts` | 管理员/产品/维护通知/产品用户的整型状态常量、中文名称与 Element Plus Tag 样式映射 |
| `src/navigation/` & `src/router/` | 路由清单、权限菜单与路由守卫 |
| `src/modules/auth/` | 登录页与会话 Store（`session.ts`） |
| `src/modules/system/` | 管理员管理（`AdminsPage.vue` + `useAdminsPage.ts`）、权限组管理（`GroupsPage.vue` + `useGroupsPage.ts`） |
| `src/modules/product/` | 产品管理（`ProductsPage.vue`）与顶部产品切换 Store（`product-store.ts`） |
| `src/modules/maintenance/` | 单产品维护通知管理（`MaintenanceNoticesPage.vue`） |
| `src/modules/product-user/` | 当前产品子库用户全生命周期管理（`ProductUsersPage.vue` + `useProductUsersPage.ts`：新建/编辑/重置密码/注销/操作日志/在线设备强制下线及注册与设备上限设置） |
| `src/modules/source/` | 推广渠道管理（`SourcesPage.vue`）、事件统计与游标分页轨迹（`SourceAnalyticsPage.vue`）、事件/平台常量（`event-types.ts`） |
| `src/modules/plan/` | 套餐管理独立分组双菜单：公共列表与弹窗壳组件（`PlanCrudPageShell.vue`）、会员套餐（`MembershipPlansPage.vue` + `useMembershipPlansPage.ts`，含 `allowCustomPrice` 与数字版本 `1~4`）、积分套餐（`PointsPlansPage.vue` + `usePointsPlansPage.ts`）及公共表单分片组件 |
| `src/modules/coupon/` | 优惠券管理（`CouponsPage.vue` + `useCouponsPage.ts`：模板 CRUD、统计、定向派发、持券作废与核销退回记录） |
| `src/modules/membership/` | 会员授权管理（`MembershipGrantsPage.vue` + `useMembershipGrantsPage.ts`：用户实时双态查询、手动授 1~4 版本与撤销重算） |
| `src/modules/order/` | 订单与异步回调管理（`OrdersPage.vue` + `useOrdersPage.ts`：正式单/归因/`params` 详情、3 天临时单、整单退款、滞留单重推履约、全局脱敏回调配置与回调任务重推） |
| `src/modules/point/` | 会员积分管理（`PointsPage.vue`、`PointUserDetailCard.vue`、`PointOpsPanel.vue`、`usePointsPage.ts`、`usePointOpsTab.ts`：分页批次查询、手动发放与核减、操作单监控重推、活动规则设置、按年流水筛选及用户页 `?userId=` 联动） |
| `src/modules/oauth/` | 第三方登录账号池（`OAuthAppsPage.vue` + `useOAuthAppsPage.ts`：主体与账号池管理）与产品第三方登录选用配置（`ProductOAuthSettingsPage.vue`） |
| `src/modules/audit/` | 操作日志与登录日志（`AuditLogList.vue` + `useAuditLogList.ts`） |

### 4.2 多子产品开发/测试联调沙盒（`frontend/apps/web/`，仅限 dev/test 环境）

| 路径 | 核心职责 |
| --- | --- |
| `packages/api-client/` | 可直接移植的零框架 Web 客户端 SDK（`platform/{types,browser,memory}`、`core/`、`session/`、`modules/{auth,user,event,plan,coupon,membership,order,point,system}`、`enums/`；自管按产品隔离的双 Token、设备码、提前/单飞刷新与 503 维护回调；支持 `npm run sdk:build` 独立构建，经 `check-sdk.mjs` 守卫） |
| `src/app/dev-gate.ts` & `AppRoot.vue` | **仅限 dev/test 环境访问门禁**（生产模式默认拦截渲染 403 提示页，不发起 API 请求；测试构建可用 `npm run build:test` 或 `VITE_ENABLE_DEV_WEB=true`）；同时承载支持一键切换健康子产品的单产品 `503` 维护遮罩 |
| `src/shared/product/` | 多子产品上下文与浏览器持久化缓存（`product-context.ts`、`useProductSwitcher.ts`）：按 `URL ?product_key → localStorage 缓存 → 默认 test` 解析；URL 接收一次合法 `product_key` 即缓存供后续所有页面直接使用，并按产品隔离登录 Token |
| `src/shared/device/` & `src/shared/captcha/` | PC / Mobile 响应式路由视图切换与设备检测；基于 `go-captcha-vue` 封装的滑动拼图验证弹窗 `SlideCaptchaModal.vue` |
| `src/modules/home/` & `src/layouts/` | PC / Mobile 双套布局（顶栏含环境徽标与无刷新子产品切换器）与联调沙盒视图（服务健康、设备码换新、当前子产品用户注册/登录/个人资料与事件上报） |
| `src/modules/commerce/` | PC / Mobile 双视图商业化联调沙盒（路由 `/commerce`：公开领券、口令兑券、实时会员双态、单套餐试算、创临时单、0 元免付确认与个人积分及跨年流水看板 `PointsSandboxCard.vue`） |

---

## 5. 高频开发任务“改哪里”速查表

| 任务类型 | 必改核心位置 | 同步动作 |
| --- | --- | --- |
| **新增/修改状态或枚举值** | `server/model/<实体>.go` → `server/data/*/ent/schema/` → 服务 `model` 重导出 → `openapi.yaml` → `frontend/apps/admin/src/shared/status.ts` | 重新生成 Ent 与双端 `api-client`；如涉 DDL 约束同步新增 Atlas `.sql` 迁移与 `atlas:hash` |
| **新增主库或产品库表/索引** | `server/data/{default,product}/ent/schema/` → `server/migrations/{master,product}/<版本>.sql` → `data/{default,product}/<表>.go` → 产品库同步升 `ProductSchemaVersion` | `go generate ./data/*/ent` + `task atlas:hash` & `atlas:validate`（存量表补唯一索引先做冲突预检），更新本文件与 `CHANGELOG.md` |
| **新增后端 HTTP 接口** | `openapi.yaml` → `services/{admin,api}/model/` → `repository/` → `biz/` → `api/v1/` → `api/router.go` → `cmd/server/wire.go` | 重新生成 Wire 与前端 `api-client`；如涉权限码同步更新 `cmd/seed` |
| **新增异步 MQ 事件或延迟事件** | `server/pkg/messaging/{event,routing}.go` → 发布端调用 `Publisher.PublishWithOptions` / `PublishDelayed` → `services/worker/consumer/handlers/<事件>.go` → `internal/worker/application.go` 注册 | 如需按事件配置延迟，配在 `analytics.event_delays` 或对应业务配置 |
| **新增定时清理任务** | `services/worker/internal/worker/purge_*.go` 实现 `purge.Task` → `application.go` 注册到 `PurgeScheduler` → `conf/config.go` 增加启停/保留期字段 | 补充 `server/tests/unit/housekeeping_test.go` |
| **新增 Admin 管理页面** | `frontend/apps/admin/src/modules/<域>/` → `src/navigation/admin-route-manifest.ts` & `admin-navigation.ts` → `src/router/routes.ts` | 仅通过 `@project/api-client` 调接口；运行 `npm run format` |

---

## 6. 常用命令速查

```bash
# 全量前后端门禁、单测、契约、构建校验（提交前必跑；未装 task CLI 的环境直接用 node scripts/validate.mjs）
task validate
node scripts/validate.mjs

# 仅跑后端静态门禁 + -race 单测与契约测试
task server:check
go -C server test -race -count=1 ./tests/unit/... ./tests/contract/...

# 显式数据库迁移（主库 + 所有产品子库）与幂等初始化
go -C server run ./cmd/migrate --scope=all --config deploy/configs/config.yaml
go -C server run ./cmd/seed --config deploy/configs/config.yaml

# 手动触发一次公共清理 / 查看 Outbox 状态
go -C server run ./services/worker/cmd/worker -config deploy/configs/config.yaml -run-once=housekeeping
go -C server run ./cmd/outbox stats --config deploy/configs/config.yaml

# OpenAPI 变更后重新生成双端前端 API Client
npm --prefix frontend/apps/admin run api:generate
npm --prefix frontend/apps/web run api:generate
```
