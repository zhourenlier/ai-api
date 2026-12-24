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
| `DB-MIGRATION-ATLAS-001` | 数据库版本化迁移演进规划（Ent + Atlas） | [database-versioned-migration.md](file:///e:/wwwroot/zhourenlier/new/docs/features/database-versioned-migration.md)<br/>架构决策：[0005-ent-atlas-versioned-migrations.md](file:///e:/wwwroot/zhourenlier/new/server/docs/adr/0005-ent-atlas-versioned-migrations.md) | 开发期沿用 Ent `Schema.Create`，全量开发完成后切至 Ent + Atlas 双库版本化迁移（`atlas_schema_revisions` 迁移历史表、`embed.FS` 执行、`--baseline` 存量打标、`CONCURRENTLY` 无锁索引与 `lock_timeout` 红线） | 2026-12-24 |
