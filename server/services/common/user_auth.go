package common

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"project.com/pkg/auth"
	"project.com/pkg/httpx"
	"project.com/pkg/observability"
)

const (
	// UserPrincipalContextKey 是在 Gin 上下文中保存可选已认证客户端用户信息的键名。
	UserPrincipalContextKey = "user_principal"
)

// UserPrincipal 描述经客户端 Bearer Token 解析出的已登录用户上下文。
type UserPrincipal struct {
	UserID     int
	ProductID  int
	DeviceCode string
}

// OptionalUserAuthMiddleware 负责在公开或混合路由上可选解析客户端 Bearer Token，过期或无效时忽略放行，跨产品时拦截 401。
type OptionalUserAuthMiddleware struct {
	verifier *auth.Verifier
	logger   *slog.Logger
	metrics  *observability.Metrics
}

// NewOptionalUserAuthMiddleware 创建客户端可选用户鉴权中间件。
func NewOptionalUserAuthMiddleware(verifier *auth.Verifier, logger *slog.Logger, metrics *observability.Metrics) *OptionalUserAuthMiddleware {
	return &OptionalUserAuthMiddleware{verifier: verifier, logger: logger, metrics: metrics}
}

// Handler 返回标准 Gin 中间件：未携带 Token 直接放行；过期或非法 Token 记录观测信息后忽略放行；合法但跨产品 Token 返回 401。
func (m *OptionalUserAuthMiddleware) Handler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		token, hasAuth := extractBearerToken(ctx.GetHeader("Authorization"))
		if !hasAuth {
			ctx.Next()
			return
		}
		if m.verifier == nil || token == "" {
			m.recordInvalidToken(ctx, "missing_or_malformed")
			ctx.Next()
			return
		}
		claims, err := m.verifier.ParseUser(token)
		if err != nil {
			m.recordInvalidToken(ctx, "invalid_or_expired")
			ctx.Next()
			return
		}
		if prod, ok := GetProductContext(ctx); ok && claims.ProductID > 0 && claims.ProductID != prod.ID {
			httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "登录凭证与当前产品不匹配")
			ctx.Abort()
			return
		}
		ctx.Set(UserPrincipalContextKey, UserPrincipal{
			UserID:     claims.UserID,
			ProductID:  claims.ProductID,
			DeviceCode: strings.TrimSpace(claims.DeviceCode),
		})
		ctx.Next()
	}
}

// recordInvalidToken 记录可选鉴权阶段忽略的无效或过期客户端 Token 观测指标与调试日志。
func (m *OptionalUserAuthMiddleware) recordInvalidToken(ctx *gin.Context, reason string) {
	if m.metrics != nil {
		m.metrics.Increment(observability.ClientTokenInvalid)
	}
	if m.logger != nil {
		m.logger.Debug("optional client token ignored", "reason", reason, "path", ctx.FullPath())
	}
}

// RequireUserAuth 返回强制要求客户端用户已登录的 Gin 中间件，未认证时直接返回 HTTP 401。
func RequireUserAuth() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		principal, ok := GetUserPrincipal(ctx)
		if !ok || principal.UserID <= 0 {
			httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录后再访问该接口")
			ctx.Abort()
			return
		}
		ctx.Next()
	}
}

// GetUserPrincipal 从 Gin 上下文中提取可选的已认证客户端用户信息。
func GetUserPrincipal(ctx *gin.Context) (UserPrincipal, bool) {
	if ctx == nil {
		return UserPrincipal{}, false
	}
	val, ok := ctx.Get(UserPrincipalContextKey)
	if !ok {
		return UserPrincipal{}, false
	}
	principal, valid := val.(UserPrincipal)
	return principal, valid
}

// extractBearerToken 从 Authorization 请求头提取 Bearer 令牌；未携带头时返回 false。
func extractBearerToken(header string) (string, bool) {
	trimmed := strings.TrimSpace(header)
	if trimmed == "" {
		return "", false
	}
	if len(trimmed) < 7 || !strings.EqualFold(trimmed[:7], "Bearer ") {
		return "", true
	}
	return strings.TrimSpace(trimmed[7:]), true
}
