# 流程日志校验

HTTP 中间件输出 JSON，字段包含时间、级别、服务、`request_id`、`action`、`result`、`code` 和 `duration_ms`。首个管理写操作还必须产生审计事件。RabbitMQ 发布和 Worker 日志必须包含 `message_id`、`event_type`、`correlation_id` 和失败原因；测试应断言成功、拒绝和失败分支均可追踪。

请求追踪、访问日志、CORS 与 HTTP 审计挂钩由 `services/common` 统一实现；业务审计记录仍由 admin 的 AuditLog Usecase 保存，二者不得混淆。

管理员写操作审计数据额外保存操作者、权限码、目标、来源 IP、User-Agent 和脱敏变更摘要；登录成功、失败和登出均写登录日志，禁止写入密码或 JWT。

统一审计中间件包裹授权与 Handler，因此记录参数绑定失败、权限拒绝、业务失败和成功。审计落库失败仅输出 `request_id`、`admin_id`、`permission`、`action`、`target_type`、`target_id`、`result`、`code` 和错误，不改变 HTTP 结果。

消息发布、重试、重复、成功和 DLQ 分支使用 `message_id`、`event_type`、`correlation_id`、`retry_count`、`result`、`code`；计数指标包括 published/publish_failure、processed/processing_failure、retried/retry_failure、duplicate 和 dead_lettered。


## ARCH-REF-001 渐进式结构优化

Consumer 统一输出既有成功/重复/失败日志，message_id、event_type、correlation_id、retry_count 和错误码不变；消息发布与重试确认失败仍分别计数。日志校验入口跟随消费包位置更新。
