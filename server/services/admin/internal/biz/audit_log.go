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

// AuditRecordInput 描述单次管理端关键写操作的审计记录入参。
type AuditRecordInput struct {
	Principal  Principal
	Permission string
	Action     string
	TargetType string
	TargetID   string
	Result     string
	ErrorCode  string
	Change     string
	Duration   time.Duration
	Meta       RequestMeta
}

// Record 写入脱敏审计记录；失败只记录结构化错误，不改变已确定的业务响应。
func (u *AuditLogUsecase) Record(ctx context.Context, input AuditRecordInput) {
	adminID := input.Principal.AdminID
	err := u.audit.CreateOperation(ctx, model.OperationLogInput{
		AdminID:        &adminID,
		ActorUsername:  input.Principal.Username,
		PermissionCode: input.Permission,
		Action:         input.Action,
		TargetType:     input.TargetType,
		TargetID:       input.TargetID,
		RequestID:      input.Meta.RequestID,
		IP:             input.Meta.IP,
		UserAgent:      input.Meta.UserAgent,
		Result:         input.Result,
		ErrorCode:      input.ErrorCode,
		ChangeSummary:  input.Change,
		DurationMS:     input.Duration.Milliseconds(),
	})
	if err != nil {
		u.logger.Error("admin audit persistence failed",
			"request_id", input.Meta.RequestID,
			"admin_id", input.Principal.AdminID,
			"permission", input.Permission,
			"action", input.Action,
			"target_type", input.TargetType,
			"target_id", input.TargetID,
			"result", input.Result,
			"code", input.ErrorCode,
			"error", err,
		)
	}
}
