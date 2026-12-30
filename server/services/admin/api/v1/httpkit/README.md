# Admin HTTP 传输层共享辅助包（`services/admin/api/v1/httpkit`）

## 职责说明

- 收口管理端 `api/v1`、`api/v1/commerce` 与 `internal/server` 共用的传输层基础辅助逻辑，消除多套平行克隆与键名漂移。
- 统一维护管理端写操作审计上下文键 `AuditTargetIDKey`（`"admin_audit_target_id"`）、授权权限码上下文键 `PermissionContextKey`（`"admin_permission"`）与 `SetAuditTargetID`。
- 统一维护管理端领域错误到标准 HTTP 状态码的映射函数 `WriteError`（完整覆盖 400/401/403/404/409/429/503/500）。
- 提供 `RequestMeta`、`CurrentPrincipal`、`ParsePage` 与 `WritePointBindError`。

## 依赖边界与禁止事项

- 仅允许依赖 `gin`、`server/model`、`server/pkg/httpx` 与 `services/admin/model`。
- 严禁依赖 `data/*`、Ent、`internal/repository` 或 `internal/biz`。
