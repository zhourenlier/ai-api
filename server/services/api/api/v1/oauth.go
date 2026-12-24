package v1

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/api/model"
	"project.com/services/common"
)

// OAuthService 定义用户端第三方多平台登录与个人中心绑定解绑的窄业务接口。
type OAuthService interface {
	AuthorizeLogin(ctx context.Context, target model.ProductTarget, input model.OAuthAuthorizeInput) (model.OAuthAuthorizeResult, error)
	AuthorizeBind(ctx context.Context, target model.ProductTarget, userID int, input model.OAuthAuthorizeInput) (model.OAuthAuthorizeResult, error)
	LoginByCallback(ctx context.Context, target model.ProductTarget, input model.OAuthCallbackInput, requestID string) (model.UserLoginResult, error)
	LoginByMiniApp(ctx context.Context, target model.ProductTarget, input model.OAuthMiniAppLoginInput, requestID string) (model.UserLoginResult, error)
	ListBindings(ctx context.Context, target model.ProductTarget, userID int) ([]model.UserOAuthBindingSummary, error)
	BindByCallback(ctx context.Context, target model.ProductTarget, userID int, input model.OAuthCallbackInput) ([]model.UserOAuthBindingSummary, error)
	BindByMiniApp(ctx context.Context, target model.ProductTarget, userID int, input model.OAuthMiniAppLoginInput) ([]model.UserOAuthBindingSummary, error)
	Unbind(ctx context.Context, target model.ProductTarget, userID int, providerCode, ip string) ([]model.UserOAuthBindingSummary, error)
}

// OAuthServer 处理用户端网页扫码、微信公众号 H5、微信小程序登录及个人中心绑定解绑 HTTP 请求。
type OAuthServer struct {
	oauth OAuthService
}

// NewOAuthServer 创建用户端第三方登录 HTTP Handler。
func NewOAuthServer(oauth OAuthService) *OAuthServer {
	return &OAuthServer{oauth: oauth}
}

type oauthAuthorizeRequest struct {
	Provider string `json:"provider"`
	AppType  string `json:"appType"`
	AppID    string `json:"appId"`
	Scope    string `json:"scope"`
}

type oauthCallbackRequest struct {
	Code  string `json:"code"`
	State string `json:"state"`
}

type oauthMiniAppRequest struct {
	Provider string `json:"provider"`
	Code     string `json:"code"`
	AppID    string `json:"appId"`
}

type oauthUnbindRequest struct {
	Provider string `json:"provider"`
}

// AuthorizeLogin 发起未登录态第三方网页扫码或微信公众号 H5 授权跳转。
func (s *OAuthServer) AuthorizeLogin(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body oauthAuthorizeRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	res, err := s.oauth.AuthorizeLogin(ctx.Request.Context(), productTarget(prod), model.OAuthAuthorizeInput{
		Provider:   body.Provider,
		AppType:    body.AppType,
		AppID:      body.AppID,
		Scope:      body.Scope,
		DeviceCode: common.GetDeviceCode(ctx),
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, res, "oauth authorize url generated")
}

// CallbackLogin 完成未登录态第三方网页扫码或微信公众号 H5 授权回调并签发双 Token。
func (s *OAuthServer) CallbackLogin(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body oauthCallbackRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	requestID, _ := ctx.Get(httpx.RequestIDKey)
	requestIDValue, _ := requestID.(string)
	result, err := s.oauth.LoginByCallback(ctx.Request.Context(), productTarget(prod), model.OAuthCallbackInput{
		Code:       body.Code,
		State:      body.State,
		DeviceCode: common.GetDeviceCode(ctx),
		Os:         common.GetDeviceOs(ctx),
		IP:         ctx.ClientIP(),
		UserAgent:  ctx.Request.UserAgent(),
	}, requestIDValue)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, oauthLoginView(result), "oauth login succeeded")
}

// MiniAppLogin 使用微信小程序 wx.login() 返回的 code 登录并签发双 Token。
func (s *OAuthServer) MiniAppLogin(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body oauthMiniAppRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	requestID, _ := ctx.Get(httpx.RequestIDKey)
	requestIDValue, _ := requestID.(string)
	result, err := s.oauth.LoginByMiniApp(ctx.Request.Context(), productTarget(prod), model.OAuthMiniAppLoginInput{
		Provider:   body.Provider,
		Code:       body.Code,
		AppID:      body.AppID,
		DeviceCode: common.GetDeviceCode(ctx),
		Os:         common.GetDeviceOs(ctx),
		IP:         ctx.ClientIP(),
		UserAgent:  ctx.Request.UserAgent(),
	}, requestIDValue)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, oauthLoginView(result), "miniapp login succeeded")
}

// ListMyBindings 查询当前登录用户已绑定的第三方平台列表。
func (s *OAuthServer) ListMyBindings(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	principal, ok := common.GetUserPrincipal(ctx)
	if !ok || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录")
		return
	}
	items, err := s.oauth.ListBindings(ctx.Request.Context(), productTarget(prod), principal.UserID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": items}, "oauth bindings loaded")
}

// AuthorizeBind 已登录用户发起 PC 扫码或微信公众号 H5 第三方账号绑定。
func (s *OAuthServer) AuthorizeBind(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	principal, ok := common.GetUserPrincipal(ctx)
	if !ok || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录")
		return
	}
	var body oauthAuthorizeRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	res, err := s.oauth.AuthorizeBind(ctx.Request.Context(), productTarget(prod), principal.UserID, model.OAuthAuthorizeInput{
		Provider:   body.Provider,
		AppType:    body.AppType,
		AppID:      body.AppID,
		Scope:      body.Scope,
		DeviceCode: common.GetDeviceCode(ctx),
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, res, "oauth bind authorize url generated")
}

// CallbackBind 已登录用户完成 PC 扫码或微信公众号 H5 绑定回调。
func (s *OAuthServer) CallbackBind(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	principal, ok := common.GetUserPrincipal(ctx)
	if !ok || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录")
		return
	}
	var body oauthCallbackRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	items, err := s.oauth.BindByCallback(ctx.Request.Context(), productTarget(prod), principal.UserID, model.OAuthCallbackInput{
		Code:       body.Code,
		State:      body.State,
		DeviceCode: common.GetDeviceCode(ctx),
		Os:         common.GetDeviceOs(ctx),
		IP:         ctx.ClientIP(),
		UserAgent:  ctx.Request.UserAgent(),
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": items}, "oauth account bound")
}

// MiniAppBind 已登录用户在微信小程序内传 code 绑定微信账号。
func (s *OAuthServer) MiniAppBind(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	principal, ok := common.GetUserPrincipal(ctx)
	if !ok || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录")
		return
	}
	var body oauthMiniAppRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	items, err := s.oauth.BindByMiniApp(ctx.Request.Context(), productTarget(prod), principal.UserID, model.OAuthMiniAppLoginInput{
		Provider:   body.Provider,
		Code:       body.Code,
		AppID:      body.AppID,
		DeviceCode: common.GetDeviceCode(ctx),
		Os:         common.GetDeviceOs(ctx),
		IP:         ctx.ClientIP(),
		UserAgent:  ctx.Request.UserAgent(),
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": items}, "miniapp account bound")
}

// Unbind 已登录用户解绑指定第三方平台账号。
func (s *OAuthServer) Unbind(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	principal, ok := common.GetUserPrincipal(ctx)
	if !ok || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录")
		return
	}
	var body oauthUnbindRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	items, err := s.oauth.Unbind(ctx.Request.Context(), productTarget(prod), principal.UserID, body.Provider, ctx.ClientIP())
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": items}, "oauth account unbound")
}

// oauthLoginView 将第三方登录结果转换为与密码/手机号登录一致的 HTTP 响应 DTO。
func oauthLoginView(result model.UserLoginResult) userLoginResponse {
	return userLoginResponse{
		Token:            result.Tokens.AccessToken,
		AccessToken:      result.Tokens.AccessToken,
		AccessExpiresAt:  result.Tokens.AccessExpiresAt,
		RefreshToken:     result.Tokens.RefreshToken,
		RefreshExpiresAt: result.Tokens.RefreshExpiresAt,
		User:             publicUserView(result.User),
	}
}
