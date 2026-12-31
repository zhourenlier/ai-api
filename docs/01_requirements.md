# 全局需求基线

后台基础能力（ADMIN-001）：提供本地管理员登录、多组 RBAC、管理员/管理员组管理、API 权限配置、操作日志和登录日志。权限目录由代码与 OpenAPI 管理；管理员逻辑删除，日志仅可查询并按受控保留期清理。

前端架构改造（FE-ARCH-001）：将管理端 Admin 与业务端 Web 改造为两个资源完全隔离的 Vue 3 应用。两个应用分别安装、构建、测试和发布，各自维护依赖、锁文件、配置、源码、测试、素材、样式、构建产物以及私有同名 `@project/api-client`，不得互相引用或通过前端根目录共享运行时代码。

## 目标

- Admin 仅兼容 PC，使用 Element Plus 构建登录、后台壳层、权限菜单和 ADMIN-001 页面；视口小于 1024px 时显示不支持终端状态，不提供移动菜单。
- Web 定位为**仅限本地开发与测试环境访问的多子产品通用联调沙盒**（生产构建默认根级拦截），兼容所有已就绪子产品：默认连接 `test`，URL 只要接收一次合法 `?product_key=<key>` 即持久化写入浏览器 `localStorage` 供后续所有页面直接使用，并支持无刷新切换子产品（按产品隔离登录 Token 与 `503` 维护态）；每条路由继续同时交付 PC 与 Mobile 页面。
- Admin 与 Web 只共同依赖仓库级治理规则和唯一 OpenAPI 契约。`Taskfile.yml`、CI、全局文档及 `server/third_party/openapi/openapi.yaml` 不属于可供应用导入的共享资源。
- 两个 API 服务继续分别使用默认端口 8000 与 8001，OpenAPI 继续管理全部前后端调用契约。

## 非目标

- FE-ARCH-001 不修改后端路由、响应、权限码、MySQL 模型、RabbitMQ 语义或 OpenAPI 行为。
- Web 本期不接入具体业务，不拆分为第三个应用，不引入 Element Plus 或移动端组件库，也不允许 PC/Mobile 互相复用展示组件、样式和素材。
- Admin 不提供移动端适配；两个前端应用之间不建立共享组件、共享工具、共享状态、共享资源或共享测试夹具。
- 本阶段不新增具体业务事件、不引入 Outbox，也不提供生产密钥、基础设施编排或邮件投递。

## 验收

- Admin 与 Web 可在各自目录独立完成全新安装、契约生成校验、格式化、Lint、类型检查、测试和生产构建；任一应用缺失时不允许由另一应用或前端根依赖兜底。
- 两个应用只能解析各自私有的 `@project/api-client`；业务源码不得直接使用 `fetch`、`axios` 或其他手写 HTTP 调用。
- Admin 完成登录、会话恢复、权限菜单、路由和操作级授权、root 保护、加载/空态/失败态以及 403/404；服务端仍为最终授权方。
- Web 在桌面、手机、平板、窗口缩放和旋转场景下选择正确终端页面，同一路由切换终端时 URL 与共享业务状态不丢失。
- `task validate` 覆盖两个独立应用、两份生成客户端、资源隔离和仓库既有约束；未执行检查及原因记录到 `docs/CHANGELOG.md`。
- 管理写操作的参数失败、权限拒绝、业务失败与成功仍由后端审计；前端错误状态保留 `requestId`，审计失败不改变业务响应。


## ARCH-REF-001 渐进式结构优化

目标为可维护性与完全兼容：统一事务作用域 Provider、集中 Repository 映射、拆分 Worker 消费管线及私有客户端、统一 Admin 路由清单并提取页面状态。现有角色、权限、失败响应、消息处理顺序、PC/Mobile 切换和可见界面均保持原样。不引入运行时依赖、数据库迁移或新业务能力。验收为既有门禁与新增行为矩阵全部通过。

## MULTI-PRODUCT-001 主库与按产品独立分库、失败兜底 Outbox 与单产品维护通知

- **主库与按产品分库**：主库仅保留管理员/RBAC/审计、产品表 `products`、单产品维护通知表 `maintenance_notices`、失败兜底 `outbox_events` 与平台幂等表；每新增一个产品即通过 RabbitMQ 异步创建独立产品数据库 `prod_<product_key>` 并执行公共产品表迁移（首批为 `users` 与 `processed_messages`），支持配置文件 `data.product.overrides` 为特定产品指定独立数据库实例。
- **后台切换与产品数据隔离**：Admin 顶栏提供产品切换器，切换后通过 `X-Product-Key` 访问对应产品子库的用户数据；API 用户端除健康检查外均强制携带 `X-Product-Key`。
- **单产品唯一维护通知**：同一 `product_id` 同时最多开启 1 条维护通知；开启后仅拦截该产品的前端 `/api/v1/*` 业务接口并返回 `503 SERVICE_MAINTENANCE`，不影响其他产品与管理后台。
- **失败兜底 Outbox 与双队列拓扑**：直连发布 RabbitMQ 失败或消费重试投递失败时写入主库 Outbox，由 Worker 自动补发并每周一定时清理超过保留期的已发送记录；队列按 `platform` / `product` 拆分并配备独立直达重试与死信队列。
- **模块化封装与 AI 规范固化**：全仓库采用高内聚模块化封装，清理历史废弃目录，所有模块具备中文介绍，所有手写函数/方法具备中文职责备注，并固化至 `AGENTS.md` 与 `OPS_DEVELOPMENT_RULES.md`。

## USER-AUTH-001 用户认证全生态（手机号短信队列登录 + 滑块验证 + 多平台第三方登录）

完整规格真源持久化于 [docs/features/user-auth-sms-captcha-oauth.md](file:///e:/wwwroot/zhourenlier/new/docs/features/user-auth-sms-captcha-oauth.md)：

- **手机号验证码登录 + 独立 `sms` 队列**：统一幂等 `/api/v1/sms/send` 经独立 `{prefix}.sms.worker` 队列异步消费下发（预留 `pkg/sms.Sender` 网关接口，默认日志输出验证码），`/api/v1/users/login/phone` 支持未注册手机号自动建号直登。
- **发短信前置滑动拼图人机验证**：基于 `go-captcha/v2` 与 `go-captcha-vue` 实现单次原子挑战坐标核验与一次性 `captchaTicket` 票据拦截，合法 `sysKey` 内部调用自动豁免。
- **多平台全终端第三方登录**：主库建立「开放平台主体 `oauth_subjects`（全平台可选） → 全局应用账号池 `oauth_apps`（骨架列 + AES-256-GCM 加密 `config jsonb`） → 产品级多应用选用 `product_oauth_apps`（支持单产品关联多个微信公众号/多个微信小程序并设默认主应用）」；产品子库以 `user_oauth_bindings` 替代 `users` 旧冗余列，实现微信（PC 扫码 + 公众号 H5 + 微信小程序）、QQ（含 `100048` 降级）、抖音、快手接入，支持同主体 `UnionID` 自动互通、各端独立保留 `open_id`、首次无 `UnionID` 后续静默回填、绑定冲突拦截及解绑防死号安全锁。

## PRODUCT-PLAN-001 产品子系统套餐中心（会员套餐 & 积分套餐）

完整规格真源持久化于 [docs/features/product-plans.md](file:///e:/wwwroot/zhourenlier/new/docs/features/product-plans.md)：

- **产品子库单表多态与二级索引**：在产品子库新增 `plans` 表，统一承载会员套餐（`plan_type=1`）与积分套餐（`plan_type=2`），金额以整数分存储，支持软删除（`deleted_at`）、支付公共扩展（`payment_config JSONB`，在 `ios_product_id` 建部分唯一二级索引，在 `wechat_mch_id`/`alipay_mch_id` 建部分二级索引）、按类型强校验的 `plan_info JSONB` 以及 `params JSONB` 自定义扩展。
- **管理后台分类型独立菜单**：Admin 新增 `'套餐'` 侧栏分组，拆分为「会员套餐」与「积分套餐」独立菜单及独立权限码，提供分页筛选、新建、编辑、启停与软删除，并同步清理 Redis 缓存。
- **客户端只读查询与脱敏缓存**：API 服务开放 `GET /api/v1/plans?type=1|2` 与 `GET /api/v1/plans/:id`，仅返回启用且未软删除的套餐，自动脱敏隐藏后端收单商户号与后台备注，经 `pkg/redisx` 防穿透缓存加速并在异常时自动回源产品子库。

### 订单、优惠券、会员版本授权与异步回调（详见 `docs/features/order-coupon-membership-payment.md`）

- **单套餐交易与零孤儿冷热分离**：1 笔订单严格绑定 1 个套餐对齐 `plans.payment_config`；支持内部受信任子系统（`sysKey`）在 `allow_custom_price=true` 时自定义价格与单笔回调覆盖；未支付仅写 `temp_orders`（3 天自动清理且绑券同步置失效不退回），支付确认短事务拆写 `orders + order_extras`（零未付孤儿数据）并删除临时单。
- **优惠券与免费支付**：支持固定减免与百分比折扣、公开/口令隐藏、领取人数与已使用人数统计，以及减免后应付为 `0` 的优惠券/0元免付统一入口；仅正式订单后台退款时原路退回优惠券。
- **会员双态与数字版本授权账本**：`user_memberships` 采用 `status=1` 永久 / `status=0 + expire_at` 定期双态与数字版本（`1=标准, 2=高级, 3=超级, 4=旗舰`），`level` 保留不覆盖；通过 `membership_grants`（订单/管理员来源）实现退款或撤销时精准重算回退。
- **统一异步队列与外部 HTTP 回调**：支付成功与退款确认采用短事务 + RabbitMQ（主库 Outbox 兜底）+ Worker 自动巡检自愈；支持产品级全局统一回调地址与 HMAC-SHA256 脱敏密钥、防假 200 校验、SSRF 拦截、无延迟插件定时重试兜底及回传 `data` 自动合并入 `orders.params`（`<= 16KB`）。

## MEMBER-POINTS-001 会员积分系统（2 位小数定点、永久/临时/活动池、按年分区与队列幂等扣退）

完整规格真源持久化于 [docs/features/member-points.md](file:///e:/wwwroot/zhourenlier/new/docs/features/member-points.md)：

- **2 位小数零浮点误差存储**：全链路采用 `BIGINT *_centi`（`100 = 1` 积分，`1 = 0.01` 积分）与纯十进制解析类型 `model.PointAmount`，超 2 位小数拒绝并返回 `400 INVALID_POINTS_PRECISION`；存量 `plans.plan_info` JSONB 零迁移向后兼容。
- **永久单行 / 临时多批 / 活动封顶续期**：产品子库 `user_points` 以部分唯一索引强制每用户永久积分物理唯一 1 行、活动积分物理唯一 1 行（受 `settings.points` 上限封顶，过期旧余额先清零记流水再累加防复活，有实际增分才刷新有效期），普通临时积分按来源批次独立记录。
- **按年独立分表、20 路 Hash 分区与全链路账本治理**：`user_point_logs_<YYYY>` 为顶层独立按年物理分表（无分区父表），建库与每日 `log_partitions` 任务自动预建当年与明年物理表且永久保留，C 端流水支持相邻双年表无缝分页；`user_points` 与 `user_coupons` 按 `user_id` 拆分为 20 个 Hash 分区；`user_point_ops` 提供全表唯一幂等、在途防超扣与两阶段预冻结/按实结算/取消解冻（`frozen_centi`），支持管理端手动核减（可选 `allowPartial`）、滞留单监控重推、用户注销同步清零作废、订单退款永久分跨桶置换补偿，以及 `point_history`（180 天终态操作单与死批次清理）和双库 `processed_messages`（30 天幂等表清理）定时治理。

## SMS-GATEWAY-001 阿里云/腾讯云真实短信网关驱动、产品级覆盖与分区流水治理

完整规格真源持久化于 [docs/features/sms-gateway.md](file:///e:/wwwroot/zhourenlier/new/docs/features/sms-gateway.md)：

- **零新增 SDK 原生双云驱动**：基于 Go 标准库在 `server/pkg/sms/` 实现阿里云 `ACS3-HMAC-SHA256` 与腾讯云 `TC3-HMAC-SHA256` 真实短信驱动，独立禁用重定向 `http.Client` 与显式请求超时，生产环境强制官方 HTTPS 域名，非生产环境允许自定义 `endpoint` 指向联调模拟桩。
- **产品级签名模板覆盖与阶梯退避**：支持产品子库 `settings.sms` 覆盖签名与 `login`/`bind` 场景模板并按优先级回退全局默认（Redis 5m 缓存 + 写后延迟双删）；RabbitMQ 在保留原 `.retry` 声明参数不变前提下新增 `.retry.2`（30s）与 `.retry.3`（60s）无冲突阶梯退避（开启延迟交换机时走 `15s→30s→60s` 延迟重投），永久错误 0 重试直入 `.dead`，网关发送成功但写日志失败时强制 `ACK` 杜绝重复发信。
- **`sms_send_logs` 按月分区表、隐私脱敏与 Admin 排障配置**：产品子库新增按月范围分区表 `sms_send_logs`（零验证码明文列、错误信息强脱敏截断、Admin 手机号恒脱敏），由 `log_partitions` 自动预建未来 3 个月子分区、由 `sms_send_logs` 任务按 90 天保留期卸载过期整月分区并兜底清理 `DEFAULT` 分区，Admin 新增「短信记录」菜单与产品签名/模板覆盖弹窗。

## RATE-LIMIT-001 全局限流与防刷（Redis 原子令牌桶 + 有界 LRU 降级 + HTTP 429）

完整规格真源持久化于 [docs/features/rate-limiting.md](file:///e:/wwwroot/zhourenlier/new/docs/features/rate-limiting.md)（架构决策 [0006-rate-limiting.md](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0006-rate-limiting.md)）：

- **双模原子限流**：`pkg/redisx` 提供 Redis 5.x 兼容单 RTT Lua 令牌桶与故障自动降级至 16 分片有界 LRU 进程内令牌桶（零新外部依赖、总上限 16384、节流告警日志与降级指标）。
- **多维度防刷与安全边界**：首批覆盖 `admin`（登录、批量查询）与 `api`（滑块、注册、多方式登录、刷新、发短信/邮件、事件上报、批量查询、领/兑券、下单与支付）共 23 条关键路由；限流挂于 `CryptoTransport` 前防解密 DoS，业务层补充脱敏手机号/邮箱维度，`sysKey` 走独立高额度桶，`/batch/query` 子请求不绕过；显式 `TrustedProxies` 防伪造 IP，CORS 暴露 `Retry-After`，支持 `enabled` 与 `dry_run` 一键切换。
- **双端 SDK 识别**：OpenAPI 23 条路由同步引用 `TooManyRequests`；Admin 与 Web 私有 `@project/api-client` 的 `ApiError` 统一解析并透出 `retryAfterSeconds`（正整数秒与 HTTP-date）及 `isRateLimited`。

## ADMIN-SECURITY-001 管理员账号安全加固（登录锁定 + IP 白名单 + 密码策略 + 谷歌验证器 2FA）

完整规格真源持久化于 [docs/features/admin-security.md](file:///e:/wwwroot/zhourenlier/new/docs/features/admin-security.md)：

- **登录失败锁定与全局 IP 白名单**：Redis 记录管理员登录失败计数与锁定状态（默认连续 5 次锁 15 分钟），超管可在管理员列表一键解锁；支持配置 `admin_security.ip_whitelist`（IP/CIDR，留空默认放行），非白名单来源在认证层直接拦截返回 `403 ADMIN_IP_FORBIDDEN`。
- **密码复杂度、自助改密与定期提醒**：强制至少 12 位且包含大/小写字母、数字、特殊字符中至少 3 类；管理员可在安全中心自助修改密码；距上次改密超过 90 天（可配 `0` 关闭）在管理后台顶部展示非阻塞提醒条。
- **谷歌验证器（TOTP 2FA）**：零新增 Go 依赖实现 RFC 6238 TOTP + AES-256-GCM 密钥落主库 + Redis 90 秒防重放；支持两步登录与管理后台 `/security` 离线二维码绑定/关闭；手机丢失由超管一键重置 2FA。

## OBSERVABILITY-001 可观测性与企业微信主动告警（Prometheus + W3C 追踪 + 企微告警）

完整规格真源持久化于 [docs/features/observability.md](file:///e:/wwwroot/zhourenlier/new/docs/features/observability.md)：

- **Prometheus 指标与独立内网端口**：四服务（`api`/`admin`/`common`/`worker`）分别在独立内网端口（默认 `127.0.0.1:9000~9003`）暴露 `/metrics` 并强制 IP/CIDR 白名单保护，采集 Go/Process、主库 `sql.DBStats`、HTTP 黄金指标与全部业务 Counter/Gauge。
- **W3C `traceparent` 全链路贯通**：HTTP 中间件解析/生成 `traceparent` 并写入 `slog trace_id`，RabbitMQ 发布与 Outbox 补发自动透传 `traceparent` 至 Worker 消费日志。
- **企业微信告警与主动巡检**：`pkg/alert` 提供企业微信群机器人 Markdown 发送器（URL `key` 脱敏 + 生产域名校验）与 Redis 静默窗口防风暴去重；Worker 周期巡检 Outbox 死信/积压、短信连续失败与 DLQ 增长并支持 `-run-once=inspect:alerts`，配套 `server/deploy/monitoring/alerts.yml`。

## ADMIN-DATA-SCOPE-001 管理员产品数据范围隔离

完整规格真源持久化于 [docs/features/admin-data-scope.md](file:///e:/wwwroot/zhourenlier/new/docs/features/admin-data-scope.md)：

- **按管理员组配置产品范围**：主库 `admin_roles` 增加 `all_products`（默认 `true`），新增多对多关联表 `admin_group_products(group_id, product_id)`；多组采用并集规则计算 `Principal.{AllProducts,AllowedProductIDs}`，`root` 组恒定全产品可见。
- **单点越权拦截与平台收敛**：`ProductScopedAuth` 路由组按 `ResolveProduct → CheckProductScope` 挂载，访问未授权产品直接返 `403 PRODUCT_FORBIDDEN`；顶栏产品切换器、产品管理与维护通知列表按授权范围收敛；Admin 管理员组弹窗支持“全部产品 / 指定产品集合”可视化配置。

## DASHBOARD-001 经营数据大盘（双库日汇总 + Redis HLL + Worker 定时聚合 + ECharts 工作台）

完整规格真源持久化于 [docs/features/dashboard.md](file:///e:/wwwroot/zhourenlier/new/docs/features/dashboard.md)：

- **双库预聚合与日活采集**：产品子库新增 `stat_daily_overview` 与 `stat_daily_plan`（`ProductSchemaVersion` 升级至 `20261231000001`），主库新增 `stat_platform_daily`；C 端鉴权成功轻量写入 Redis HyperLogLog 日活；Worker 每 10 分钟滚动刷新当日并每日 01:00 固化前日，支持 `-run-once=rollup:stats`。
- **双视角接口与 ECharts 工作台**：新增 `system.dashboard.read`（平台全局，严格按授权产品范围聚合）与 `product.dashboard.read`（单产品，受 `CheckProductScope` 保护）；Admin 工作台按需引入 `echarts` 呈现 KPI 卡片、双趋势图、产品排行、转化漏斗及套餐/渠道 Top 10。
