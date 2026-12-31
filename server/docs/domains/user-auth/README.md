# user-auth（后端认证全生态业务域）

本目录维护用户认证全生态（账号密码、手机号短信队列登录、滑动拼图人机验证、微信 PC/公众号 H5/微信小程序 + QQ + 抖音 + 快手第三方登录与绑定）的后端业务域规格。

- **完整需求与架构真源**：见 [docs/features/user-auth-sms-captcha-oauth.md](file:///e:/wwwroot/zhourenlier/new/docs/features/user-auth-sms-captcha-oauth.md) 与 [docs/features/sms-gateway.md](file:///e:/wwwroot/zhourenlier/new/docs/features/sms-gateway.md)。
- **后端核心代码索引**：
  - 共享枚举与配置：`server/model/{user,user_rules,user_log,user_session,product_setting,sms,sms_log,oauth}.go`、`server/conf/{sms_config,captcha_config,oauth_config}.go`
  - 基础设施包：`server/pkg/sms/`（含日志桩、`aliyun_sender.go` ACS3 与 `tencent_sender.go` TC3 原生驱动、错误码分级与脱敏）、`server/pkg/captcha/`、`server/pkg/oauthx/`、`server/pkg/redisx/{sms_store,captcha_store,oauth_store}.go`
  - 主库模型与 DAO：`server/data/default/ent/schema/{oauth_subject,oauth_app,product_oauth_app}.go`、`server/data/default/{oauth_subject,oauth_app,product_oauth_app}.go`
  - 产品库模型与 DAO：`server/data/product/ent/schema/{user,user_session,user_oauth_binding,sms_send_log}.go`、`server/data/product/{user,user_session_tx,user_oauth_binding,user_write_tx,sms_send_log,partitions,setting}.go`
  - 服务用例：`server/services/admin/internal/biz/{oauth_app,sms}.go`、`server/services/api/internal/biz/{auth_config,captcha,sms,user,user_phone_login,user_session,oauth}.go`、`server/services/worker/consumer/handlers/sms_send.go`、`server/services/worker/internal/worker/{adapter_sms,purge_sms_send_logs}.go`
- **关键流程日志与排障指标**：
  - 短信下发 Worker 日志：`sms.code.dispatched`、`sms.message.processed`、`sms.send_log.write_failed`、`sms_send_logs.purge.product_finished`；指标：`sms_dispatched_total`、`sms_dispatched_failures_total`、`sms_send_log_write_failures_total`、`sms_send_logs_purged_total`；
  - QQ UnionID 降级日志：`qq oauth unionid not enabled on open platform, fallback to openid only`（`100048` 自动降级）；
  - Redis 性能边界：拼图核验、短信防刷、OAuth `state` 消费均为单次 Lua 原子脚本（兼容 Redis 5.x+，禁用 `KEEPTTL`/`GETDEL`），产品 OAuth 配置带 5 分钟缓存与故障回源。
