# 重要功能性需求本地归档索引（AI 新会话必读）

本目录持久化留存全项目所有**重要功能性需求与业务域架构规格文档**。

> **AI 新会话读取与维护准则**：
> 1. 开启新会话接手或扩展任意业务模块前，必须先查阅本索引及对应需求文档，严格遵守已确认的业务决策、唯一键约束、多端兼容策略与防呆边界，禁止凭空推翻既有设计。
> 2. 凡新增或重构重要功能性需求，严禁仅将方案留在会话临时脑图中，必须在本目录新增或更新对应的 `<domain>.md` 并登记到下表。

## 已归档核心功能需求清单

| 需求域编号 | 功能域名称 | 本地文档路径 | 核心覆盖范围 | 最近更新 |
| :--- | :--- | :--- | :--- | :--- |
| `SMS-PHONE-LOGIN-001`<br/>`CAPTCHA-SLIDE-001`<br/>`OAUTH-MULTI-PLATFORM-001` | 用户认证全生态（短信队列登录 + 滑块人机验证 + 多平台第三方登录） | [user-auth-sms-captcha-oauth.md](file:///e:/wwwroot/zhourenlier/new/docs/features/user-auth-sms-captcha-oauth.md)<br/>后端域：[server/docs/domains/user-auth/README.md](file:///e:/wwwroot/zhourenlier/new/server/docs/domains/user-auth/README.md)<br/>前端域：[frontend/docs/domains/user-auth/README.md](file:///e:/wwwroot/zhourenlier/new/frontend/docs/domains/user-auth/README.md) | 手机号未注册自动建号直登、独立 `sms` 队列幂等下发、发短信前置滑动拼图票据；微信（PC 扫码 + 多公众号 H5 + 多微信小程序）+ QQ（含 `100048` 降级）+ 抖音 + 快手统一接入、开放平台主体与 `config jsonb` 账号池、两级寻址互通、首次无 `UnionID` 自动回填、解绑防死号 | 2026-12-24 |
| `INTERNAL-AUTH-CRYPTO-001` | 内部子系统 `sysKey` 鉴权与客户端混合传输加密 | [internal-api.md](file:///e:/wwwroot/zhourenlier/new/docs/internal-api.md) | `Authorization: sysKey <HS256 JWT>` 免用户登录调用、多密钥轮换、IP 白名单与黑名单路由；客户端 `RSA-OAEP-2048 + AES-256-GCM` 请求与响应 `data` 加密及后台加解密调试工具 | 2026-12-23 |
| `MULTI-PRODUCT-001` | 主库与按产品独立分库、失败兜底 Outbox 与单产品维护通知 | [01_requirements.md](file:///e:/wwwroot/zhourenlier/new/docs/01_requirements.md) / [0002-database-per-product.md](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0002-database-per-product.md) / [0003-publish-fallback-outbox.md](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0003-publish-fallback-outbox.md) | 主库 `project_master` + 产品独立子库 `project_<key>`、`X-Product-Key` 解析为整数 `productId`、单产品 `503 SERVICE_MAINTENANCE` 拦截、RabbitMQ 直连发布 + 主库唯一 Outbox 补发与定时清理 | 2026-12-23 |
| `DB-MIGRATION-ATLAS-001` | Atlas 全量版本化迁移与日志表按月分区（已落地） | [database-versioned-migration.md](file:///e:/wwwroot/zhourenlier/new/docs/features/database-versioned-migration.md)<br/>架构决策：[0005-ent-atlas-versioned-migrations.md](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0005-ent-atlas-versioned-migrations.md) | 彻底停用 Ent `Schema.Create`，全部表与字段改动收口至 `server/migrations/{master,product}` 并由 `atlasexec` 调用 `atlas CLI` 执行；产品子库 `source_event_logs` 与 `user_operation_logs` 升级为按月 `PARTITION BY RANGE (created_at)` 分区表 + `DEFAULT` 兜底分区；Worker `log_partitions` 定时预建未来 3 个月分区，`source_analytics` 自动 `DETACH CONCURRENTLY + DROP` 过期整月分区（`user_operation_logs` 永久保留） | 2026-12-25 |
| `PRODUCT-PLAN-001` | 产品子系统套餐中心（会员套餐 & 积分套餐） | [product-plans.md](file:///e:/wwwroot/zhourenlier/new/docs/features/product-plans.md)<br/>后端域：[server/docs/domains/plan/README.md](file:///e:/wwwroot/zhourenlier/new/server/docs/domains/plan/README.md)<br/>前端域：[frontend/docs/domains/plan/README.md](file:///e:/wwwroot/zhourenlier/new/frontend/docs/domains/plan/README.md) | 产品子库单表多态 `plans`（整数分售价/划线价、编码/角标/排序、软删除、`payment_config` JSONB 表达式二级索引、`plan_info` 按类型强校验、`params` 扩展）、Admin 独立“套餐”分组与会员/积分双菜单软删除 CRUD、C 端按类型列表与唯一详情脱敏只读 API 及 Redis 读缓存 | 2026-12-25 |
| `ORDER-COUPON-MEMBERSHIP-001` | 订单、优惠券、会员套餐授权与支付退款中心 | [order-coupon-membership-payment.md](file:///e:/wwwroot/zhourenlier/new/docs/features/order-coupon-membership-payment.md) | 一单一套餐（`allow_custom_price` 支持 `sysKey` 子系统改价）、临时单迁正式单 + 3 天未付清理不退券 + `order_extras` 零孤儿 `source_id` 归因、优惠券/0元免付统一队列入口、用户会员永久/定期双态与 1~4 数字版本授权回收、后台退款原路退券及全局/单笔 `order_callbacks` 异步回调通知 | 2026-12-25 |
