package server

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	"project.com/services/admin/api/v1/httpkit"
	"project.com/services/admin/internal/biz"
	"project.com/services/admin/model"
)

// AuthMiddleware 将管理端 IP 白名单、认证、单路由权限授权与写操作遥测适配为 Gin 中间件。
type AuthMiddleware struct {
	config *conf.Configs
	auth   *biz.AuthUsecase
	audit  *biz.AuditLogUsecase
	logger *slog.Logger
}

// NewAuthMiddleware 创建管理端认证、授权与写操作遥测中间件适配器。
func NewAuthMiddleware(config *conf.Configs, auth *biz.AuthUsecase, audit *biz.AuditLogUsecase, logger *slog.Logger) *AuthMiddleware {
	if logger == nil {
		logger = slog.Default()
	}
	return &AuthMiddleware{config: config, auth: auth, audit: audit, logger: logger}
}

// WriteTelemetry 记录管理端传输层写操作遥测日志，显式排除只读请求与只读聚合查询 /admin/v1/batch/query。
func (m *AuthMiddleware) WriteTelemetry() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Next()
		method := ctx.Request.Method
		if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
			return
		}
		if ctx.FullPath() == "/admin/v1/batch/query" {
			return
		}
		requestID, _ := ctx.Get(httpx.RequestIDKey)
		m.logger.Info("admin audit event", "request_id", requestID, "action", ctx.FullPath(), "status", ctx.Writer.Status())
	}
}

// Authenticate 校验全局 IP 白名单、Bearer 凭据和会话并将认证主体写入下游上下文；聚合查询子请求复用外层主体。
func (m *AuthMiddleware) Authenticate() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if m.config != nil && !m.config.AdminSecurity.IsAdminIPAllowed(ctx.ClientIP()) {
			httpx.Failure(ctx, http.StatusForbidden, "ADMIN_IP_FORBIDDEN", "当前 IP 不在管理后台白名单内")
			ctx.Abort()
			return
		}
		authHeader := ctx.GetHeader("Authorization")
		if cached, ok := httpx.VerifiedPrincipal(ctx.Request.Context(), authHeader); ok {
			if principal, valid := cached.(model.Principal); valid {
				ctx.Set(model.PrincipalContextKey, principal)
				ctx.Next()
				return
			}
		}
		token := strings.TrimPrefix(authHeader, "Bearer ")
		if token == "" || token == authHeader {
			httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "缺少登录凭据")
			ctx.Abort()
			return
		}
		principal, err := m.auth.Authenticate(ctx.Request.Context(), token)
		if err != nil {
			writeError(ctx, err)
			ctx.Abort()
			return
		}
		ctx.Set(model.PrincipalContextKey, principal)
		ctx.Next()
	}
}

// Authorize 只读取已认证主体并校验路由权限，不重复执行登录认证。
func (m *AuthMiddleware) Authorize(permission string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		value, ok := ctx.Get(model.PrincipalContextKey)
		principal, valid := value.(model.Principal)
		if !ok || !valid {
			httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "缺少登录凭据")
			ctx.Abort()
			return
		}
		if err := m.auth.Authorize(principal, permission); err != nil {
			writeError(ctx, err)
			ctx.Abort()
			return
		}
		ctx.Set(httpkit.PermissionContextKey, permission)
		ctx.Next()
	}
}

// CheckProductScope 校验当前管理员是否被授权访问请求头解析出的目标产品，越权直接返回 403 PRODUCT_FORBIDDEN。
func (m *AuthMiddleware) CheckProductScope() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		value, ok := ctx.Get(model.PrincipalContextKey)
		principal, valid := value.(model.Principal)
		if !ok || !valid {
			httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "缺少登录凭据")
			ctx.Abort()
			return
		}
		if principal.AllProducts {
			ctx.Next()
			return
		}
		productCtx, ok := httpmw.RequireProductContext(ctx)
		if !ok {
			return
		}
		if !principal.CanAccessProduct(productCtx.ID) {
			httpx.Failure(ctx, http.StatusForbidden, "PRODUCT_FORBIDDEN", "当前管理员无权访问该产品")
			ctx.Abort()
			return
		}
		ctx.Next()
	}
}

// Audit 在授权和 Handler 外层记录所有管理写操作结果，包括拒绝与参数错误。
func (m *AuthMiddleware) Audit(permission, action, targetType string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		started := time.Now()
		ctx.Next()
		value, ok := ctx.Get(model.PrincipalContextKey)
		principal, valid := value.(model.Principal)
		if !ok || !valid {
			return
		}
		result := "success"
		if ctx.Writer.Status() >= http.StatusBadRequest {
			result = "failure"
		}
		codeValue, _ := ctx.Get(httpx.ResponseCodeKey)
		code, _ := codeValue.(string)
		targetID := ctx.Param("id")
		if generated, exists := ctx.Get(httpkit.AuditTargetIDKey); exists {
			if generatedID, valid := generated.(string); valid {
				targetID = generatedID
			}
		}
		meta := httpkit.RequestMeta(ctx)
		m.audit.Record(ctx.Request.Context(), biz.AuditRecordInput{
			Principal:  principal,
			Permission: permission,
			Action:     action,
			TargetType: targetType,
			TargetID:   targetID,
			Result:     result,
			ErrorCode:  code,
			Change:     action,
			Duration:   time.Since(started),
			Meta:       meta,
		})
	}
}

// writeError 将认证或授权领域错误转换为统一 HTTP 响应。
func writeError(ctx *gin.Context, err error) {
	httpkit.WriteError(ctx, err)
}
