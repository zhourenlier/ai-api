// Package httpkit 提供管理端 HTTP 传输层共享的审计上下文、领域错误映射与参数解析辅助能力。
package httpkit

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	sharedmodel "project.com/model"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
)

// AuditTargetIDKey 是管理端写接口向审计中间件传递新建目标 ID 的唯一上下文键名。
const AuditTargetIDKey = "admin_audit_target_id"

// PermissionContextKey 是授权中间件向下游写入本次命中路由权限码的唯一上下文键名。
const PermissionContextKey = "admin_permission"

// SetAuditTargetID 将写操作生成的目标主键写入 Gin 上下文，供审计中间件落盘记录。
func SetAuditTargetID(ctx *gin.Context, targetID int) {
	ctx.Set(AuditTargetIDKey, strconv.Itoa(targetID))
}

// WriteError 将管理端领域错误映射为统一 HTTP 状态码与标准错误信封。
func WriteError(ctx *gin.Context, err error) {
	typed, ok := model.AsError(err)
	if !ok {
		httpx.Failure(ctx, http.StatusInternalServerError, "INTERNAL_ERROR", "服务暂时不可用")
		return
	}
	if typed.Kind == model.ErrorRateLimited {
		httpx.TooManyRequests(ctx, typed.Code, typed.Message, typed.RetryAfterSeconds)
		return
	}
	status := map[model.ErrorKind]int{
		model.ErrorInvalid:         http.StatusBadRequest,
		model.ErrorUnauthenticated: http.StatusUnauthorized,
		model.ErrorForbidden:       http.StatusForbidden,
		model.ErrorNotFound:        http.StatusNotFound,
		model.ErrorConflict:        http.StatusConflict,
		model.ErrorRateLimited:     http.StatusTooManyRequests,
		model.ErrorUnavailable:     http.StatusServiceUnavailable,
		model.ErrorInternal:        http.StatusInternalServerError,
	}[typed.Kind]
	if status == 0 {
		status = http.StatusInternalServerError
	}
	httpx.Failure(ctx, status, typed.Code, typed.Message)
}

// RequestMeta 提取请求追踪号、客户端 IP 与 User-Agent 供认证和审计日志使用。
func RequestMeta(ctx *gin.Context) model.RequestMeta {
	return model.RequestMeta{
		RequestID: httpx.RequestID(ctx),
		IP:        ctx.ClientIP(),
		UserAgent: ctx.GetHeader("User-Agent"),
	}
}

// CurrentPrincipal 读取管理端认证中间件写入上下文的当前管理员主体信息。
func CurrentPrincipal(ctx *gin.Context) model.Principal {
	value, _ := ctx.Get(model.PrincipalContextKey)
	principal, _ := value.(model.Principal)
	return principal
}

// ParsePage 提取并归一化管理端分页查询参数。
func ParsePage(ctx *gin.Context) model.Page {
	page, pageSize := httpx.ParsePage(ctx)
	return model.Page{Page: page, PageSize: pageSize}
}

// WritePointBindError 将包含积分浮点精度校验的 JSON 绑定错误转换为统一 400 业务码。
func WritePointBindError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, sharedmodel.ErrInvalidPointsPrecision):
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_POINTS_PRECISION", "积分最多支持 2 位小数")
	case errors.Is(err, sharedmodel.ErrPointsOutOfRange):
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "积分数值超出允许范围")
	default:
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
	}
}
