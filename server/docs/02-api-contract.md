# API 契约与错误码规范

权威契约为 `server/third_party/openapi/openapi.yaml`（当前版本 `0.3.0`）。所有 JSON 响应使用统一信封 `{ code, message, data, requestId }`；列表使用 `page`、`pageSize`、`items`、`total`；后台管理接口使用 Bearer JWT 和操作级 `x-permission`，产品域与用户端业务接口强制要求请求头 `X-Product-Key`。

## 1. HTTP 状态码总表（仅使用以下标准状态码）

| HTTP 状态码 | 领域错误分类 (`ErrorKind`) | 适用场景 |
| --- | --- | --- |
| `200 OK` | — | 查询、更新、删除、登录、登出成功（`code: "OK"`） |
| `201 Created` | — | 创建资源成功：新增产品、新增维护通知、注册用户等（`code: "OK"`） |
| `202 Accepted` | — | 异步任务已受理：手动重新投递建库任务（`code: "OK"`） |
| `400 Bad Request` | `invalid` | 参数校验失败、格式非法、缺少 `X-Product-Key` |
| `401 Unauthorized` | `unauthenticated` | 未认证、JWT 过期或会话失效 |
| `403 Forbidden` | `forbidden` | 无权限、root 保护、产品未就绪或已停用 |
| `404 Not Found` | `not_found` | 资源或产品不存在 |
| `409 Conflict` | `conflict` | 唯一键冲突、状态机不允许（如重复开启同产品维护通知） |
| `429 Too Many Requests` | `rate_limited` | 请求触发速率限制（`RATE_LIMITED`）或配额超限（`QUOTA_EXCEEDED`），响应头携带 `Retry-After`（秒） |
| `500 Internal Server Error` | `internal` | 内部依赖故障或未预期错误（触发告警） |
| `503 Service Unavailable` | `unavailable` | 单产品维护中（`SERVICE_MAINTENANCE`）或产品数据库不可用（`PRODUCT_DB_UNAVAILABLE`） |

## 2. API 业务响应码字典（`code`）

- **成功**：`OK`
- **限流与配额域（ADR 0006）**：
  - `RATE_LIMITED`（429）：请求频率超出限流阈值（响应头含 `Retry-After` 建议等待秒数）
  - `QUOTA_EXCEEDED`（429）：周期调用配额或业务额度已耗尽（响应头含 `Retry-After` 重置秒数）
- **通用与鉴权（兼容既有）**：`INVALID_REQUEST`、`INVALID_CREDENTIALS`、`UNAUTHORIZED`、`FORBIDDEN`、`ROOT_PROTECTED`、`NOT_FOUND`、`CONFLICT`、`INTERNAL_ERROR`、`ADMIN_EXISTS`、`ADMIN_GROUP_EXISTS`、`INVALID_ADMIN`、`INVALID_GROUP`、`INVALID_GROUP_REFERENCE`、`INVALID_PASSWORD`、`INVALID_PERMISSION`、`INVALID_STATUS`、`ROOT_GROUP_CONFLICT`、`SESSION_CONFLICT`、`PASSWORD_HASH_FAILED`、`SESSION_ID_FAILED`、`TOKEN_ISSUE_FAILED`
- **维护通知域**：
  - `SERVICE_MAINTENANCE`（503）：当前产品维护中（`message` 为维护文案，`data` 携带 `{ title, content, startAt, endAt }`）
  - `INVALID_MAINTENANCE_NOTICE`（400）：维护通知参数非法
  - `MAINTENANCE_NOTICE_NOT_FOUND`（404）：维护通知不存在
  - `MAINTENANCE_ALREADY_ACTIVE`（409）：该产品已有开启中的维护通知
  - `MAINTENANCE_ACTIVE_PROTECTED`（409）：开启中的维护通知不可直接删除
- **产品与分库域**：
  - `PRODUCT_KEY_REQUIRED`（400）：缺少请求头 `X-Product-Key`
  - `PRODUCT_KEY_INVALID`（400）：产品标识格式不符合 `^[a-z][a-z0-9_]{1,31}$`
  - `INVALID_PRODUCT`（400）：产品参数非法
  - `PRODUCT_NOT_FOUND`（404）：产品不存在
  - `PRODUCT_ALREADY_EXISTS`（409）：`productKey` 或 `dbName` 已存在
  - `PRODUCT_UNAVAILABLE`（403）：产品非 `ready` 状态
  - `PRODUCT_PROVISION_NOT_ALLOWED`（409）：当前状态不允许手动重新建库
  - `PRODUCT_DB_UNAVAILABLE`（503）：产品数据库不可达或目标库缺失
- **产品用户域**：
  - `INVALID_USER`（400）：用户参数非法
  - `USER_NOT_FOUND`（404）：用户不存在
  - `USER_ALREADY_EXISTS`（409）：当前产品下用户名或手机号已存在
  - `USER_DISABLED`（403）：用户已停用

## 3. 消息队列与 Outbox 错误码字典（绑定投递去向）

| 阶段 | `code` | 投递决策 |
| --- | --- | --- |
| **发布与 Outbox** | `PUBLISH_CONFIRM_FAILED` / `RETRY_CONFIRM_FAILED` | 自动写入主库 Outbox（`pending`） |
| | `OUTBOX_WRITE_FAILED` | 立即告警（消费侧退回原队列不丢失） |
| | `OUTBOX_RELAY_FAILED` | 指数退避更新 `next_retry_at` |
| | `OUTBOX_MESSAGE_DEAD` | 标记 `status=dead` 并告警 |
| **入口校验** | `INVALID_EVENT` / `UNKNOWN_EVENT` | 永久失败 → 直接进 `.dead` |
| | `DUPLICATE_MESSAGE` | 幂等跳过 → 直接 ACK |
| **产品库与幂等** | `MSG_PRODUCT_NOT_FOUND` / `MSG_PRODUCT_DISABLED` | 永久失败 → 直接进 `.dead` |
| | `MSG_PRODUCT_NOT_READY` / `MSG_PRODUCT_DB_UNAVAILABLE` | 可重试 → 进 `.retry` |
| | `IDEMPOTENCY_CHECK_FAILED` / `IDEMPOTENCY_WRITE_FAILED` | 可重试 → 进 `.retry` |
| **建库与业务** | `PROVISION_INVALID_TARGET` / `HANDLER_PERMANENT_FAILED` | 永久失败 → 直接进 `.dead`（建库回写 `failed`） |
| | `PROVISION_LOCK_BUSY` / `PROVISION_DDL_FAILED` / `PROVISION_STATE_UPDATE_FAILED` / `HANDLER_FAILED` | 可重试 → 进 `.retry` |
| | `MSG_MAX_ATTEMPTS_EXCEEDED` | 终止重试 → 进 `.dead` 并告警 |
