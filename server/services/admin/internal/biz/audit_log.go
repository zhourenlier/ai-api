package biz

import (
	"context"
	"log/slog"
	"time"

	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

type AuditLogUsecase struct {
	audit  repository.AuditLogRepository
	logger *slog.Logger
}

// NewAuditLogUsecase 创建带失败遥测的审计日志业务用例。
func NewAuditLogUsecase(audit repository.AuditLogRepository, logger *slog.Logger) *AuditLogUsecase {
	return &AuditLogUsecase{audit: audit, logger: logger}
}

// ListOperations 分页查询只读操作审计日志。
func (u *AuditLogUsecase) ListOperations(ctx context.Context, action, result string, page Page) ([]model.OperationLog, int, error) {
	return u.audit.ListOperations(ctx, action, result, page)
}

// GetOperation 查询单条只读操作审计日志。
func (u *AuditLogUsecase) GetOperation(ctx context.Context, id int) (*model.OperationLog, error) {
	return u.audit.GetOperation(ctx, id)
}

// ListLogins 分页查询只读登录日志。
func (u *AuditLogUsecase) ListLogins(ctx context.Context, username, result string, page Page) ([]model.LoginLog, int, error) {
	return u.audit.ListLogins(ctx, username, result, page)
}

// Record 写入脱敏审计记录；失败只记录结构化错误，不改变已确定的业务响应。
func (u *AuditLogUsecase) Record(ctx context.Context, principal Principal, permission, action, targetType, targetID, result, errorCode, change string, duration time.Duration, meta RequestMeta) {
	adminID := principal.AdminID
	err := u.audit.CreateOperation(ctx, model.OperationLogInput{AdminID: &adminID, ActorUsername: principal.Username, PermissionCode: permission, Action: action, TargetType: targetType, TargetID: targetID, RequestID: meta.RequestID, IP: meta.IP, UserAgent: meta.UserAgent, Result: result, ErrorCode: errorCode, ChangeSummary: change, DurationMS: duration.Milliseconds()})
	if err != nil {
		u.logger.Error("admin audit persistence failed", "request_id", meta.RequestID, "admin_id", principal.AdminID, "permission", permission, "action", action, "target_type", targetType, "target_id", targetID, "result", result, "code", errorCode, "error", err)
	}
}
