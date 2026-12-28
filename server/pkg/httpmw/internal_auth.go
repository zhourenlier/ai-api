package httpmw

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	sharedmodel "project.com/model"
	"project.com/pkg/httpx"
	"project.com/pkg/internalauth"
)

// handleInternalAuth 校验 Authorization: sysKey 内部令牌、禁止路由与目标用户启用状态，校验失败直接拒绝且不降级。
func (m *OptionalUserAuthMiddleware) handleInternalAuth(ctx *gin.Context, token string) {
	prod, _ := GetProductContext(ctx)
	route := ctx.FullPath()
	if route == "" {
		route = ctx.Request.URL.Path
	}
	verified, err := m.internal.Verify(internalauth.VerifyRequest{
		Token:      token,
		ClientIP:   ctx.ClientIP(),
		Method:     ctx.Request.Method,
		Route:      route,
		ProductKey: prod.Key,
	})
	if err != nil {
		status, code, msg := mapInternalAuthError(err)
		m.logInternalCall(ctx, "", prod.ID, 0, "reject", code)
		httpx.Failure(ctx, status, code, msg)
		ctx.Abort()
		return
	}
	if status, code, msg := m.verifyInternalUserEnabled(ctx, prod.ID, verified.UserID); code != "" {
		m.logInternalCall(ctx, verified.ClientID, prod.ID, verified.UserID, "reject", code)
		httpx.Failure(ctx, status, code, msg)
		ctx.Abort()
		return
	}
	ctx.Set(UserPrincipalContextKey, UserPrincipal{
		UserID:     verified.UserID,
		ProductID:  prod.ID,
		DeviceCode: verified.DeviceCode,
		Internal:   true,
		ClientID:   verified.ClientID,
		SkipCrypto: !verified.EncryptRequired,
	})
	m.logInternalCall(ctx, verified.ClientID, prod.ID, verified.UserID, "allow", "OK")
	ctx.Next()
}

// verifyInternalUserEnabled 仅校验内部代操作的目标用户存在且处于启用状态（跳过会话与设备上限检查）。
func (m *OptionalUserAuthMiddleware) verifyInternalUserEnabled(ctx *gin.Context, productID, userID int) (int, string, string) {
	if m.loader == nil || productID <= 0 {
		return 0, "", ""
	}
	state, found, err := m.loader.LoadAuthState(ctx.Request.Context(), productID, userID)
	if err != nil {
		return http.StatusServiceUnavailable, "AUTH_STATE_UNAVAILABLE", "认证服务暂不可用，请稍后重试"
	}
	if found && state.Status == sharedmodel.UserStatusEnabled {
		return 0, "", ""
	}
	fresh, freshFound, reloadErr := m.loader.ReloadAuthState(ctx.Request.Context(), productID, userID)
	if reloadErr != nil {
		return http.StatusServiceUnavailable, "AUTH_STATE_UNAVAILABLE", "认证服务暂不可用，请稍后重试"
	}
	if freshFound && fresh.Status == sharedmodel.UserStatusEnabled {
		return 0, "", ""
	}
	return http.StatusUnauthorized, "INTERNAL_USER_INVALID", "目标用户不存在或未启用"
}

// mapInternalAuthError 将 internalauth 领域错误映射为稳定的 HTTP 状态码与 UPPER_SNAKE_CASE 业务码。
func mapInternalAuthError(err error) (int, string, string) {
	switch {
	case errors.Is(err, internalauth.ErrRouteForbidden):
		return http.StatusForbidden, "INTERNAL_ROUTE_FORBIDDEN", "内部令牌禁止访问该接口"
	case errors.Is(err, internalauth.ErrClientDisabled):
		return http.StatusForbidden, "INTERNAL_CLIENT_DISABLED", "内部调用方已停用"
	case errors.Is(err, internalauth.ErrIPForbidden):
		return http.StatusForbidden, "INTERNAL_IP_FORBIDDEN", "来源 IP 未在内部白名单内"
	case errors.Is(err, internalauth.ErrProductForbidden):
		return http.StatusForbidden, "INTERNAL_PRODUCT_FORBIDDEN", "产品标识未在内部授权范围内"
	case errors.Is(err, internalauth.ErrTokenExpired):
		return http.StatusUnauthorized, "INTERNAL_TOKEN_EXPIRED", "内部令牌已过期或超过允许有效期"
	default:
		return http.StatusUnauthorized, "INTERNAL_TOKEN_INVALID", "内部鉴权令牌无效"
	}
}

// logInternalCall 记录不含令牌与请求体的结构化内部调用审计日志。
func (m *OptionalUserAuthMiddleware) logInternalCall(ctx *gin.Context, clientID string, productID, userID int, result, code string) {
	if m.logger == nil {
		return
	}
	reqID, _ := ctx.Get(httpx.RequestIDKey)
	m.logger.Info("internal.call",
		"client_id", clientID,
		"method", ctx.Request.Method,
		"route", ctx.FullPath(),
		"product_id", productID,
		"uid", userID,
		"result", result,
		"code", code,
		"request_id", reqID,
	)
}
