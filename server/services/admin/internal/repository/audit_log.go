package repository

import (
	"context"
	"time"

	data "project.com/data/default"
	"project.com/data/default/operate"
	"project.com/services/admin/model"
)

type AuditLogRepository interface {
	CreateLogin(context.Context, model.LoginLogInput) error
	CreateOperation(context.Context, model.OperationLogInput) error
	ListOperations(context.Context, string, string, model.Page) ([]model.OperationLog, int, error)
	GetOperation(context.Context, int) (*model.OperationLog, error)
	ListLogins(context.Context, string, string, model.Page) ([]model.LoginLog, int, error)
	Purge(context.Context, time.Time, time.Time) (int, int, error)
}

type auditLogRepository struct {
	loginLogs     *data.AdminLoginLogProvider
	operationLogs *data.AdminOperationLogProvider
	operate       *operate.AdminOperateProvider
}

// NewAuditLogRepository 创建审计日志模块的持久化无关仓储。
func NewAuditLogRepository(loginLogs *data.AdminLoginLogProvider, operationLogs *data.AdminOperationLogProvider, operateProvider *operate.AdminOperateProvider) AuditLogRepository {
	return &auditLogRepository{loginLogs: loginLogs, operationLogs: operationLogs, operate: operateProvider}
}

// CreateLogin 写入登录审计记录。
func (r *auditLogRepository) CreateLogin(ctx context.Context, input model.LoginLogInput) error {
	value := data.LoginLogInput{AdminID: input.AdminID, Username: input.Username, Event: input.Event, Result: input.Result, Reason: input.Reason, RequestID: input.RequestID, IP: input.IP, UserAgent: input.UserAgent}
	return mapInternalError(r.loginLogs.Create(ctx, value))
}

// CreateOperation 写入脱敏操作审计记录。
func (r *auditLogRepository) CreateOperation(ctx context.Context, input model.OperationLogInput) error {
	value := data.OperationLogInput{AdminID: input.AdminID, ActorUsername: input.ActorUsername, PermissionCode: input.PermissionCode, Action: input.Action, TargetType: input.TargetType, TargetID: input.TargetID, RequestID: input.RequestID, IP: input.IP, UserAgent: input.UserAgent, Result: input.Result, ErrorCode: input.ErrorCode, ChangeSummary: input.ChangeSummary, DurationMS: input.DurationMS}
	return mapInternalError(r.operationLogs.Create(ctx, value))
}

// ListOperations 分页查询操作审计日志。
func (r *auditLogRepository) ListOperations(ctx context.Context, action, result string, page model.Page) ([]model.OperationLog, int, error) {
	items, total, err := r.operationLogs.List(ctx, action, result, pageData(page))
	if err != nil {
		return nil, 0, mapInternalError(err)
	}
	values := make([]model.OperationLog, 0, len(items))
	for _, item := range items {
		values = append(values, operationLogModel(item))
	}
	return values, total, nil
}

// GetOperation 查询单条操作审计日志。
func (r *auditLogRepository) GetOperation(ctx context.Context, id int) (*model.OperationLog, error) {
	item, err := r.operationLogs.Get(ctx, id)
	if err != nil {
		return nil, mapReadError(err)
	}
	value := operationLogModel(item)
	return &value, nil
}

// ListLogins 分页查询登录日志。
func (r *auditLogRepository) ListLogins(ctx context.Context, username, result string, page model.Page) ([]model.LoginLog, int, error) {
	items, total, err := r.loginLogs.List(ctx, username, result, pageData(page))
	if err != nil {
		return nil, 0, mapInternalError(err)
	}
	values := make([]model.LoginLog, 0, len(items))
	for _, item := range items {
		values = append(values, loginLogModel(item))
	}
	return values, total, nil
}

// Purge 在事务中清理两类过期日志。
func (r *auditLogRepository) Purge(ctx context.Context, operationBefore, loginBefore time.Time) (int, int, error) {
	operations, logins, err := r.operate.PurgeLogs(ctx, operationBefore, loginBefore)
	return operations, logins, mapInternalError(err)
}
