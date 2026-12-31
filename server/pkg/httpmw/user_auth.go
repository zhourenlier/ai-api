package httpmw

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	sharedmodel "project.com/model"
	"project.com/pkg/auth"
	"project.com/pkg/httpx"
	"project.com/pkg/internalauth"
	"project.com/pkg/observability"
)

const (
	// UserPrincipalContextKey 是在 Gin 上下文中保存可选已认证客户端用户信息的键名。
	UserPrincipalContextKey = "user_principal"
	// userAuthRejectKey 是在 Gin 上下文中记录可选鉴权拒绝原因的内部键名，供 RequireUserAuth 区分错误码。
	userAuthRejectKey = "user_auth_reject"
)

const (
	authRejectExpired     = "expired"
	authRejectKicked      = "kicked"
	authRejectRevoked     = "revoked"
	authRejectUnavailable = "unavailable"
)

// UserPrincipal 描述经客户端 Bearer Token 或内部 sysKey 令牌解析并验证通过后的用户上下文。
type UserPrincipal struct {
	UserID     int
	ProductID  int
	SessionID  string
	TokenGen   int
	DeviceCode string
	Internal   bool
	ClientID   string
	SkipCrypto bool
}

// UserSessionAuthState 描述单个在线会话在鉴权缓存中的代号与上一代宽限截止时间。
type UserSessionAuthState struct {
	Gen            int        `json:"gen"`
	PrevValidUntil *time.Time `json:"prevValidUntil,omitempty"`
}

// UserAuthState 描述单个用户在鉴权缓存中的账号状态与全部在线会话集合。
type UserAuthState struct {
	Status   int                             `json:"status"`
	Sessions map[string]UserSessionAuthState `json:"sessions"`
}

// UserAuthStateLoader 定义鉴权中间件读取用户在线会话状态与失效原因的窄接口（隔离数据层）。
type UserAuthStateLoader interface {
	LoadAuthState(ctx context.Context, productID, userID int) (UserAuthState, bool, error)
	ReloadAuthState(ctx context.Context, productID, userID int) (UserAuthState, bool, error)
	LoadRevokeReason(ctx context.Context, productID int, sessionID string) (int, error)
}

// OptionalUserAuthMiddleware 负责在公开或混合路由上可选解析并校验客户端 Bearer Token 或内部 sysKey 令牌。
type OptionalUserAuthMiddleware struct {
	verifier    *auth.Verifier
	internal    *internalauth.Verifier
	loader      UserAuthStateLoader
	dauRecorder func(ctx context.Context, productID, userID int)
	logger      *slog.Logger
	metrics     *observability.Metrics
}

// NewOptionalUserAuthMiddleware 创建客户端可选用户鉴权中间件。
func NewOptionalUserAuthMiddleware(verifier *auth.Verifier, logger *slog.Logger, metrics *observability.Metrics) *OptionalUserAuthMiddleware {
	return &OptionalUserAuthMiddleware{verifier: verifier, logger: logger, metrics: metrics}
}

// SetDAURecorder 挂载可选的产品日活（DAU）打点回调，鉴权成功时以零阻塞方式记录活跃用户。
func (m *OptionalUserAuthMiddleware) SetDAURecorder(fn func(ctx context.Context, productID, userID int)) *OptionalUserAuthMiddleware {
	m.dauRecorder = fn
	return m
}

// SetStateLoader 挂载只读用户鉴权状态加载器，启用在线会话与 Token 代号实时校验。
func (m *OptionalUserAuthMiddleware) SetStateLoader(loader UserAuthStateLoader) *OptionalUserAuthMiddleware {
	m.loader = loader
	return m
}

// SetInternalVerifier 挂载内部 sysKey 验签器，启用子系统免用户登录代调用能力。
func (m *OptionalUserAuthMiddleware) SetInternalVerifier(verifier *internalauth.Verifier) *OptionalUserAuthMiddleware {
	m.internal = verifier
	return m
}

// InternalOnlyHandler 返回仅处理内部 sysKey 鉴权的轻量 Gin 中间件：完全忽略无头或客户端 Bearer 请求，仅校验显式 sysKey 令牌。
func (m *OptionalUserAuthMiddleware) InternalOnlyHandler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		authHeader := ctx.GetHeader("Authorization")
		if cached, ok := httpx.VerifiedPrincipal(ctx.Request.Context(), authHeader); ok {
			if principal, valid := cached.(UserPrincipal); valid && principal.Internal {
				ctx.Set(UserPrincipalContextKey, principal)
				ctx.Next()
				return
			}
		}
		scheme, token, hasAuth := extractAuthToken(authHeader)
		if !hasAuth || scheme != authSchemeSysKey {
			ctx.Next()
			return
		}
		m.handleInternalAuth(ctx, token)
	}
}

// Handler 返回标准 Gin 中间件：未携带 Token 放行；聚合子请求复用外层已验主体；sysKey 走内部鉴权；Bearer 走在线态校验。
func (m *OptionalUserAuthMiddleware) Handler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		authHeader := ctx.GetHeader("Authorization")
		if cached, ok := httpx.VerifiedPrincipal(ctx.Request.Context(), authHeader); ok {
			if principal, valid := cached.(UserPrincipal); valid {
				ctx.Set(UserPrincipalContextKey, principal)
				ctx.Next()
				return
			}
		}
		scheme, token, hasAuth := extractAuthToken(authHeader)
		if !hasAuth {
			ctx.Next()
			return
		}
		if scheme == authSchemeSysKey {
			m.handleInternalAuth(ctx, token)
			return
		}
		if scheme != authSchemeBearer || m.verifier == nil || token == "" {
			m.recordInvalidToken(ctx, "missing_or_malformed")
			ctx.Next()
			return
		}
		claims, err := m.verifier.ParseUser(token)
		if err != nil {
			if errors.Is(err, auth.ErrTokenExpired) {
				ctx.Set(userAuthRejectKey, authRejectExpired)
				m.recordInvalidToken(ctx, "expired")
			} else {
				m.recordInvalidToken(ctx, "invalid")
			}
			ctx.Next()
			return
		}
		if prod, ok := GetProductContext(ctx); ok && claims.ProductID > 0 && claims.ProductID != prod.ID {
			httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "登录凭证与当前产品不匹配")
			ctx.Abort()
			return
		}
		if reject := m.verifySessionState(ctx, claims); reject != "" {
			ctx.Set(userAuthRejectKey, reject)
			m.recordInvalidToken(ctx, reject)
			ctx.Next()
			return
		}
		ctx.Set(UserPrincipalContextKey, UserPrincipal{
			UserID:     claims.UserID,
			ProductID:  claims.ProductID,
			SessionID:  strings.TrimSpace(claims.SessionID),
			TokenGen:   claims.TokenGen,
			DeviceCode: strings.TrimSpace(claims.DeviceCode),
		})
		if m.dauRecorder != nil && claims.ProductID > 0 && claims.UserID > 0 {
			m.dauRecorder(ctx.Request.Context(), claims.ProductID, claims.UserID)
		}
		ctx.Next()
	}
}

// verifySessionState 经只读状态加载器校验会话是否在线、用户是否启用及 Token 代号是否处于当前代或宽限期内。
func (m *OptionalUserAuthMiddleware) verifySessionState(ctx *gin.Context, claims *auth.UserClaims) string {
	if m.loader == nil {
		return ""
	}
	sid := strings.TrimSpace(claims.SessionID)
	if sid == "" {
		return authRejectRevoked
	}
	state, found, err := m.loader.LoadAuthState(ctx.Request.Context(), claims.ProductID, claims.UserID)
	if err != nil {
		return authRejectUnavailable
	}
	if isSessionTokenValid(state, found, sid, claims.TokenGen) {
		return ""
	}
	if shouldReloadAuthState(state, found, sid, claims.TokenGen) {
		fresh, freshFound, reloadErr := m.loader.ReloadAuthState(ctx.Request.Context(), claims.ProductID, claims.UserID)
		if reloadErr != nil {
			return authRejectUnavailable
		}
		if isSessionTokenValid(fresh, freshFound, sid, claims.TokenGen) {
			return ""
		}
		state, found = fresh, freshFound
	}
	if found && state.Status == sharedmodel.UserStatusEnabled {
		if _, online := state.Sessions[sid]; online {
			return authRejectRevoked
		}
	}
	return m.resolveSessionRejectReason(ctx, claims.ProductID, sid)
}

// isSessionTokenValid 判断给定鉴权态下目标会话是否在线且 Token 代号处于当前代或有效宽限期内。
func isSessionTokenValid(state UserAuthState, found bool, sid string, tokenGen int) bool {
	if !found || state.Status != sharedmodel.UserStatusEnabled {
		return false
	}
	sess, ok := state.Sessions[sid]
	if !ok {
		return false
	}
	if tokenGen == sess.Gen {
		return true
	}
	return tokenGen == sess.Gen-1 && sess.PrevValidUntil != nil && time.Now().Before(*sess.PrevValidUntil)
}

// shouldReloadAuthState 判断是否可能因缓存回填竞态导致误判，决定是否需要绕过缓存直查数据库复核。
func shouldReloadAuthState(state UserAuthState, found bool, sid string, tokenGen int) bool {
	if !found || state.Status != sharedmodel.UserStatusEnabled {
		return true
	}
	sess, ok := state.Sessions[sid]
	if !ok {
		return true
	}
	return tokenGen > sess.Gen
}

// resolveSessionRejectReason 在会话不在线时按主键查询失效原因，精准区分被挤下线与其他吊销。
func (m *OptionalUserAuthMiddleware) resolveSessionRejectReason(ctx *gin.Context, productID int, sessionID string) string {
	reason, err := m.loader.LoadRevokeReason(ctx.Request.Context(), productID, sessionID)
	if err == nil && reason == sharedmodel.SessionRevokeReasonKicked {
		return authRejectKicked
	}
	return authRejectRevoked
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

// RequireUserAuth 返回强制要求客户端用户已登录的 Gin 中间件，按失效原因返回精确 HTTP 401 业务码。
func RequireUserAuth() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		principal, ok := GetUserPrincipal(ctx)
		if ok && principal.UserID > 0 {
			ctx.Next()
			return
		}
		reject, _ := ctx.Get(userAuthRejectKey)
		switch reject {
		case authRejectExpired:
			httpx.Failure(ctx, http.StatusUnauthorized, "TOKEN_EXPIRED", "登录凭证已过期，请刷新后重试")
		case authRejectKicked:
			httpx.Failure(ctx, http.StatusUnauthorized, "TOKEN_KICKED", "账号已在其他设备登录，当前设备已下线")
		case authRejectRevoked:
			httpx.Failure(ctx, http.StatusUnauthorized, "TOKEN_REVOKED", "登录状态已失效，请重新登录")
		case authRejectUnavailable:
			httpx.Failure(ctx, http.StatusServiceUnavailable, "AUTH_STATE_UNAVAILABLE", "认证服务暂不可用，请稍后重试")
		default:
			httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录后再访问该接口")
		}
		ctx.Abort()
	}
}

// RequireInternalSysKey 返回仅允许受信任内部子系统 sysKey 调用的 Gin 中间件，禁止普通客户端 Bearer Token 访问敏感资产写接口。
func RequireInternalSysKey() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		principal, ok := GetUserPrincipal(ctx)
		if !ok || principal.UserID <= 0 {
			httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "缺少有效的内部鉴权凭据")
			ctx.Abort()
			return
		}
		if !principal.Internal {
			httpx.Failure(ctx, http.StatusForbidden, "INTERNAL_AUTH_REQUIRED", "该接口仅限内部子系统 sysKey 调用")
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

const (
	authSchemeBearer = "bearer"
	authSchemeSysKey = "syskey"
)

// extractAuthToken 从 Authorization 请求头识别认证方案（Bearer / sysKey）与令牌正文；未携带头时返回 hasAuth=false。
func extractAuthToken(header string) (string, string, bool) {
	trimmed := strings.TrimSpace(header)
	if trimmed == "" {
		return "", "", false
	}
	if len(trimmed) >= 7 && strings.EqualFold(trimmed[:7], "Bearer ") {
		return authSchemeBearer, strings.TrimSpace(trimmed[7:]), true
	}
	if len(trimmed) >= 7 && strings.EqualFold(trimmed[:7], "sysKey ") {
		return authSchemeSysKey, strings.TrimSpace(trimmed[7:]), true
	}
	return "", "", true
}
