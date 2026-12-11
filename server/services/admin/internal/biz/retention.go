package biz

import (
	"context"
	"time"

	"project.com/services/admin/internal/repository"
)

type RetentionUsecase struct{ audit repository.AuditLogRepository }

// NewRetentionUsecase 创建日志保留期清理用例。
func NewRetentionUsecase(audit repository.AuditLogRepository) *RetentionUsecase {
	return &RetentionUsecase{audit: audit}
}

// PurgeLogs 在事务中按固定保留期清理日志，只能由受控外部调度调用。
func (u *RetentionUsecase) PurgeLogs(ctx context.Context) (int, int, error) {
	return u.audit.Purge(ctx, time.Now().AddDate(-1, 0, 0), time.Now().AddDate(0, -6, 0))
}
