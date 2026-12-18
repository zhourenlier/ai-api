package worker

import (
	"context"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
)

// adminAuditLogPurgeTask 将主库管理员操作日志与登录日志的保留期清理纳入 Worker 公共串行清理服务。
type adminAuditLogPurgeTask struct {
	operationLogs *defaultdata.AdminOperationLogProvider
	loginLogs     *defaultdata.AdminLoginLogProvider
	location      *time.Location
	operationDays int
	loginDays     int
	logger        *slog.Logger
}

// newAdminAuditLogPurgeTask 创建主库管理员操作日志与登录日志清理任务。
func newAdminAuditLogPurgeTask(
	operationLogs *defaultdata.AdminOperationLogProvider,
	loginLogs *defaultdata.AdminLoginLogProvider,
	location *time.Location,
	operationDays int,
	loginDays int,
	logger *slog.Logger,
) *adminAuditLogPurgeTask {
	if location == nil {
		location = time.FixedZone("Asia/Shanghai", 8*3600)
	}
	if operationDays <= 0 {
		operationDays = 365
	}
	if loginDays <= 0 {
		loginDays = 180
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &adminAuditLogPurgeTask{
		operationLogs: operationLogs,
		loginLogs:     loginLogs,
		location:      location,
		operationDays: operationDays,
		loginDays:     loginDays,
		logger:        logger,
	}
}

// Name 返回管理员审计日志清理任务在公共清理服务中的稳定名称。
func (t *adminAuditLogPurgeTask) Name() string {
	return "admin_audit_logs"
}

// Clean 按受控保留天数串行删除主库过期的管理员操作日志与登录日志。
func (t *adminAuditLogPurgeTask) Clean(ctx context.Context) (int64, error) {
	now := time.Now().In(t.location)
	opDeleted, err := t.operationLogs.PurgeBefore(ctx, now.AddDate(0, 0, -t.operationDays))
	if err != nil {
		return 0, err
	}
	loginDeleted, err := t.loginLogs.PurgeBefore(ctx, now.AddDate(0, 0, -t.loginDays))
	if err != nil {
		return int64(opDeleted), err
	}
	t.logger.Info("admin_audit_logs.purge.finished",
		"operation_logs_deleted", opDeleted,
		"login_logs_deleted", loginDeleted,
	)
	return int64(opDeleted + loginDeleted), nil
}
