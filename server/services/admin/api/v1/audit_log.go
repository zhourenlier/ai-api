package v1

import (
	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
)

type AuditLogServer struct{ auditLogs AuditLogService }

// NewAuditLogServer 创建审计日志 HTTP Handler。
func NewAuditLogServer(auditLogs AuditLogService) *AuditLogServer {
	return &AuditLogServer{auditLogs: auditLogs}
}

// ListOperations 分页返回只读操作审计日志。
func (s *AuditLogServer) ListOperations(ctx *gin.Context) {
	current := page(ctx)
	items, total, err := s.auditLogs.ListOperations(ctx.Request.Context(), ctx.Query("action"), ctx.Query("result"), current)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, pageResponse[operationLogResponse]{Items: operationLogViews(items), Total: total, Page: current.Page, PageSize: current.PageSize}, "ok")
}

// GetOperation 返回单条只读操作审计日志。
func (s *AuditLogServer) GetOperation(ctx *gin.Context) {
	item, err := s.auditLogs.GetOperation(ctx.Request.Context(), id(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, operationLogView(*item), "ok")
}

// ListLogins 分页返回只读登录日志。
func (s *AuditLogServer) ListLogins(ctx *gin.Context) {
	current := page(ctx)
	items, total, err := s.auditLogs.ListLogins(ctx.Request.Context(), ctx.Query("username"), ctx.Query("result"), current)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, pageResponse[loginLogResponse]{Items: loginLogViews(items), Total: total, Page: current.Page, PageSize: current.PageSize}, "ok")
}
