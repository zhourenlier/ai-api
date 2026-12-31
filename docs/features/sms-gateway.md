# 短信网关驱动、产品级模板覆盖、阶梯退避投递与发送流水治理（`SMS-GATEWAY-001`）

> **持久化真源**：本规格记录阿里云/腾讯云原生短信网关驱动、全局与产品级签名模板覆盖、RabbitMQ 无冲突阶梯指数退避、`sms_send_logs` 按月分区表（90 天清理）及 Admin 查询配置页面的全部架构与安全约定。

---

## 1. 业务目标与范围

1. **零新增第三方 SDK 的双云原生驱动（`server/pkg/sms/`）**：
   - 基于 Go 标准库（`net/http`、`crypto/hmac`、`crypto/sha256`、`context.WithTimeout`）原生实现阿里云 V3 **`ACS3-HMAC-SHA256`**（`aliyun_sender.go`）与腾讯云 V3 **`TC3-HMAC-SHA256`**（`tencent_sender.go`），与现有 `LogSender` 共享 `Sender` 接口；
   - 持有独立 `http.Client`（禁止 30x 自动重定向）+ 单次 `Send` 显式超时控制；
   - 生产环境（`prod` / `production`）强制使用云厂商官方 HTTPS 域名，仅非生产环境（`dev`/`development`/`local`/`test`）允许配置自定义 `endpoint` 指向本地 `httptest` 模拟桩。
2. **多产品差异化签名与场景模板覆盖**：
   - 全局配置位于 `server/conf/sms_config.go`（`sms.provider`、`sms.http_timeout`、`sms.sign_name`、`sms.scenes.{login,bind}`、`sms.aliyun.*`、`sms.tencent.*`），其中阿里云短信 AK/SK 留空时自动继承一级 `aliyun.access_key_id/secret`；
   - 产品级覆盖存储于产品子库 `settings` 表（`key = "sms"`），经 `redisx.GetOrLoad` 缓存 5 分钟，Admin 修改后执行 `DeleteDetached` + 延迟双删；
   - **合并优先级**：
     - 签名：产品场景签名 → 产品默认签名 → 全局场景签名 → 全局默认签名；
     - 模板：产品场景模板 → 全局场景模板；
     - 云通道（`aliyun` / `tencent`）合并后仍缺失签名或模板时，直接判定永久错误 `SMS_TEMPLATE_NOT_CONFIGURED`，写入失败流水并直入 `.dead`。
3. **错误码分级、无冲突阶梯退避与防重复发信保护**：
   - **成功（`status=1`）**：`LogSender`、阿里云 `Code == "OK"`、腾讯云 `Response.Error == nil && SendStatusSet[0].Code == "Ok"`（双层校验）；
   - **瞬时错误（`status=2` 重试中 / 达上限 `status=3` 失败）**：网络/超时、HTTP `408/429/5xx`、阿里云 `isp.SYSTEM_ERROR`/`Throttling*`/`ServiceUnavailable`/`InternalError*`、腾讯云 `InternalError*`/`RequestLimitExceeded*`/`ResourceUnavailable`/`*TimeOut*`；
   - **永久错误（`status=3`，0 重试直入 `.dead`）**：签名/模板未配置或非法、余额不足、黑名单/敏感词、AK/SK 鉴权失败、单号频控等（阿里云 `isv.*`/`InvalidAccessKeyId*`/`SignatureDoesNotMatch*`；腾讯云 `AuthFailure.*`/`FailedOperation.Signature*`/`FailedOperation.Template*`/`FailedOperation.InsufficientBalance*`/`LimitExceeded.PhoneNumber*`）；
   - **无冲突阶梯指数退避**：严禁修改既有 `{prefix}.sms.worker.retry`（15s）队列参数；在 `pkg/messaging/topology.go` 额外幂等声明 `{prefix}.sms.worker.retry.2`（30s）与 `{prefix}.sms.worker.retry.3`（60s），DLX 均指回 `{prefix}.sms.worker`；开启延迟交换机时走 `15s → 30s → 60s` 延迟重投；`consumer` 通过包私有上下文键向 Handler 透传 `DeliveryMeta{RetryCount, MaxAttempts}`；
   - **两条生产保护红线**：
     1. 写 `sms_send_logs` 使用 `context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)`，确保网关超时后失败记录仍可靠落盘；
     2. 云网关 `Send` 已成功但写 `sms_send_logs` 瞬时失败时，仅记录 `ERROR` 日志并递增 `sms_send_log_write_failures_total`，仍返回 `nil`（`ACK`），绝不重试防止重复发信。

---

## 2. 数据库迁移、按月分区与隐私红线

- **产品子库版本迁移**：`server/migrations/product/20261230000002_add_sms_send_logs.sql`（同步升级 `model.ProductSchemaVersion = "20261230000002"` 与 `atlas.sum`）。
- **物理表结构 `sms_send_logs`（`PARTITION BY RANGE ("created_at")` + `sms_send_logs_default`）**：
  - 复合主键：`("id", "created_at")`；
  - 字段：`message_id`、`correlation_id`、`phone`、`scene`、`provider`、`sign_name`、`template_id`、`status`（`1=成功, 2=重试中, 3=失败`）、`retry_count`、`duration_ms`、`provider_request_id`、`provider_serial_no`、`error_code`、`error_message`、`created_at`；
  - **隐私底线**：表结构严禁包含 `code` 或 `template_params` 列；`error_message` 入库前必经 `sms.SanitizeErrorMessage` 抹除验证码明文、手机号及 URL AK/Signature 参数并截断至 500 字符；Admin 查询响应中 `phone` 恒经 `sharedmodel.MaskPhone` 脱敏返回。
  - **索引设计**：
    - `smssendlog_created_at_id` (`created_at DESC, id DESC`)：支撑默认按时间倒序分页；
    - `smssendlog_phone_created_at` (`phone, created_at DESC`)：支撑按完整手机号精准排障；
    - `smssendlog_status_created_at` (`status, created_at DESC`)：支撑失败/重试状态筛选；
    - `smssendlog_message_id_created_at` (`message_id, created_at DESC`)：支撑按消息 ID 追踪多次尝试轨迹；
    - `smssendlog_created_at_brin` (`USING brin (created_at)`)：支撑 90 天清理与 `DEFAULT` 分区兜底扫描。
- **分区预建与 90 天自动清理**：
  - `TableSMSSendLogs = "sms_send_logs"` 已注册进 `data/product/partitions.go` 的 `ManagedMonthlyPartitionTables`，建库与每日 `log_partitions` 任务自动预建当月及未来 3 个月子分区；
  - Worker 新增独立清理任务 `sms_send_logs`（`worker.housekeeping.tasks.sms_send_logs`，默认 `enabled: true, retention_days: 90`），复用 `DropExpiredMonthlyPartitions`（短事务 `lock_timeout=3s` 卸载 + `DROP` 过期整月分区）+ `runBatchLoop` 分批删除 `DEFAULT` 分区超 90 天残留行，并累加 `sms_send_logs_purged_total` 指标。

---

## 3. Admin API 契约、权限与页面

- **权限码**：主库新增 `product.sms.read`（查看短信发送记录）；产品短信覆盖配置复用 `product.setting.read` / `product.setting.update`。
- **接口清单（挂载于 Admin `ProductScopedAuth` 分组）**：
  - `GET /admin/v1/sms-logs`（`listAdminSmsLogs`，权限 `product.sms.read`）：按 `phone`（完整精确筛选）、`scene`、`status`、`provider`、`messageId`、`startAt`、`endAt` 分页查询脱敏短信流水；
  - `GET /admin/v1/product-settings/sms`（`getProductSmsSetting`，权限 `product.setting.read`）：返回产品覆盖配置、只读全局默认配置（绝不返回 AK/SK）及实时合并后的生效签名/模板；
  - `PATCH /admin/v1/product-settings/sms`（`updateProductSmsSetting`，经 `auditAuth` 绑定 `product.setting.update` 与操作审计）：更新产品默认签名与场景覆盖（空串清除覆盖回退全局），写后清理并延迟双删 Redis 缓存。
- **前端页面（`frontend/apps/admin/src/modules/sms/`）**：
  - 挂载于侧栏「产品」分组 → `短信记录`（`/sms-logs`），包含 `ProductContextBanner`、`watch(currentProductKey)` 自动刷新、多维筛选表与右上角「签名与模板设置」弹窗。

---

## 4. 关键指标与排障日志

- **可观测指标（`server/pkg/observability/metrics.go`）**：
  - `sms_dispatched_total`：成功投递数；
  - `sms_dispatched_failures_total`：投递失败数（含瞬时与永久）；
  - `sms_send_log_write_failures_total`：写 `sms_send_logs` 失败计数（发生告警但不阻断已成功发信的 ACK）；
  - `sms_send_logs_purged_total`：90 天清理删除行数。
- **结构化日志事件**：`sms.code.dispatched`、`sms.message.processed`、`sms.send_log.write_failed`、`sms_send_logs.purge.product_finished`。
