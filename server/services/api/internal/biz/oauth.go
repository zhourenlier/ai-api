package biz

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/oauthx"
	"project.com/pkg/redisx"
	"project.com/services/api/internal/repository"
	"project.com/services/api/model"
)

// OAuthStateStore 定义第三方网页授权一次性 state 与小程序 session_key 的存储窄接口。
type OAuthStateStore interface {
	SaveState(ctx context.Context, state string, payload redisx.OAuthStatePayload, ttl time.Duration) error
	ConsumeState(ctx context.Context, state string) (redisx.OAuthStatePayload, bool, error)
	SaveMiniSession(ctx context.Context, productID, userID, oauthAppID int, cipherText string, ttl time.Duration) error
}

// OAuthUsecase 承载用户端 PC 扫码、微信公众号 H5 网页授权、微信小程序登录及个人中心绑定解绑用例。
type OAuthUsecase struct {
	cfg      *conf.Configs
	repo     repository.OAuthRepository
	registry *oauthx.Registry
	store    OAuthStateStore
	users    *UserUsecase
}

// NewOAuthUsecase 创建用户端第三方多平台登录业务用例。
func NewOAuthUsecase(
	cfg *conf.Configs,
	repo repository.OAuthRepository,
	registry *oauthx.Registry,
	store OAuthStateStore,
	users *UserUsecase,
) *OAuthUsecase {
	return &OAuthUsecase{
		cfg:      cfg,
		repo:     repo,
		registry: registry,
		store:    store,
		users:    users,
	}
}

// AuthorizeLogin 构造未登录态的 PC 网站扫码或微信公众号 H5 授权跳转链接并签发一次性 state。
func (u *OAuthUsecase) AuthorizeLogin(ctx context.Context, target model.ProductTarget, input model.OAuthAuthorizeInput) (model.OAuthAuthorizeResult, error) {
	return u.buildAuthorizeURL(ctx, target, input, sharedmodel.OAuthSceneLogin, 0)
}

// AuthorizeBind 构造已登录用户的 PC 网站扫码或微信公众号 H5 绑定跳转链接并签发绑定态 state。
func (u *OAuthUsecase) AuthorizeBind(ctx context.Context, target model.ProductTarget, userID int, input model.OAuthAuthorizeInput) (model.OAuthAuthorizeResult, error) {
	return u.buildAuthorizeURL(ctx, target, input, sharedmodel.OAuthSceneBind, userID)
}

// LoginByCallback 核验并一次性消费网页扫码或公众号 H5 的 state，置换三方身份后完成自动归并/建号与双 Token 签发。
func (u *OAuthUsecase) LoginByCallback(ctx context.Context, target model.ProductTarget, input model.OAuthCallbackInput, requestID string) (model.UserLoginResult, error) {
	deviceCode := strings.TrimSpace(input.DeviceCode)
	if deviceCode == "" {
		return model.UserLoginResult{}, model.NewError(model.ErrorInvalid, "DEVICE_CODE_REQUIRED", "请求头缺少设备标识 X-Device-Code")
	}
	payload, appCfg, identity, err := u.verifyAndExchangeWebCallback(ctx, target, verifyCallbackInput{
		Code:          input.Code,
		State:         input.State,
		DeviceCode:    deviceCode,
		ExpectedScene: sharedmodel.OAuthSceneLogin,
	})
	if err != nil {
		return model.UserLoginResult{}, err
	}
	user, created, err := u.repo.FindOrCreateUserByOAuth(ctx, target.ID, model.OAuthResolveUserInput{
		Provider:   payload.Provider,
		AppType:    payload.AppType,
		SubjectID:  appCfg.SubjectID,
		OAuthAppID: appCfg.OAuthAppID,
		AppID:      appCfg.AppID,
		OpenID:     identity.OpenID,
		UnionID:    identity.UnionID,
		Nickname:   identity.Nickname,
	})
	if err != nil {
		return model.UserLoginResult{}, err
	}
	return u.users.IssueOAuthLoginSession(ctx, target, user, created, loginSessionIssueInput{
		DeviceCode: deviceCode,
		Os:         sharedmodel.NormalizeDeviceOs(input.Os),
		IP:         input.IP,
		UserAgent:  input.UserAgent,
		LoginWay:   sharedmodel.OAuthRegisterWay(payload.Provider, payload.AppType),
	}, requestID)
}

// LoginByMiniApp 使用微信小程序 wx.login() 返回的 code 置换身份，支持同主体自动与网站/公众号互通并签发双 Token。
func (u *OAuthUsecase) LoginByMiniApp(ctx context.Context, target model.ProductTarget, input model.OAuthMiniAppLoginInput, requestID string) (model.UserLoginResult, error) {
	deviceCode := strings.TrimSpace(input.DeviceCode)
	if deviceCode == "" {
		return model.UserLoginResult{}, model.NewError(model.ErrorInvalid, "DEVICE_CODE_REQUIRED", "请求头缺少设备标识 X-Device-Code")
	}
	appCfg, identity, err := u.exchangeMiniAppIdentity(ctx, target, input.Provider, input.Code, input.AppID)
	if err != nil {
		return model.UserLoginResult{}, err
	}
	user, created, err := u.repo.FindOrCreateUserByOAuth(ctx, target.ID, model.OAuthResolveUserInput{
		Provider:   appCfg.Provider,
		AppType:    appCfg.AppType,
		SubjectID:  appCfg.SubjectID,
		OAuthAppID: appCfg.OAuthAppID,
		AppID:      appCfg.AppID,
		OpenID:     identity.OpenID,
		UnionID:    identity.UnionID,
		Nickname:   identity.Nickname,
	})
	if err != nil {
		return model.UserLoginResult{}, err
	}
	u.cacheMiniSessionKey(ctx, target.ID, user.ID, appCfg.OAuthAppID, identity.SessionKey)
	return u.users.IssueOAuthLoginSession(ctx, target, user, created, loginSessionIssueInput{
		DeviceCode: deviceCode,
		Os:         sharedmodel.NormalizeDeviceOs(input.Os),
		IP:         input.IP,
		UserAgent:  input.UserAgent,
		LoginWay:   sharedmodel.OAuthRegisterWay(appCfg.Provider, appCfg.AppType),
	}, requestID)
}

// ListBindings 查询当前登录用户在个人中心已绑定的第三方平台列表。
func (u *OAuthUsecase) ListBindings(ctx context.Context, target model.ProductTarget, userID int) ([]model.UserOAuthBindingSummary, error) {
	return u.repo.ListUserBindings(ctx, target.ID, userID)
}

// BindByCallback 核验绑定态 state 并完成当前登录用户的 PC 扫码或微信公众号 H5 账号绑定。
func (u *OAuthUsecase) BindByCallback(ctx context.Context, target model.ProductTarget, userID int, input model.OAuthCallbackInput) ([]model.UserOAuthBindingSummary, error) {
	payload, appCfg, identity, err := u.verifyAndExchangeWebCallback(ctx, target, verifyCallbackInput{
		Code:           input.Code,
		State:          input.State,
		DeviceCode:     input.DeviceCode,
		ExpectedScene:  sharedmodel.OAuthSceneBind,
		ExpectedUserID: userID,
	})
	if err != nil {
		return nil, err
	}
	if err := u.repo.BindOAuthToUser(ctx, target.ID, userID, model.OAuthBindInput{
		Provider:   payload.Provider,
		AppType:    payload.AppType,
		SubjectID:  appCfg.SubjectID,
		OAuthAppID: appCfg.OAuthAppID,
		AppID:      appCfg.AppID,
		OpenID:     identity.OpenID,
		UnionID:    identity.UnionID,
		Nickname:   identity.Nickname,
		IP:         input.IP,
	}); err != nil {
		return nil, err
	}
	return u.repo.ListUserBindings(ctx, target.ID, userID)
}

// BindByMiniApp 在微信小程序内将微信身份绑定到当前已登录用户。
func (u *OAuthUsecase) BindByMiniApp(ctx context.Context, target model.ProductTarget, userID int, input model.OAuthMiniAppLoginInput) ([]model.UserOAuthBindingSummary, error) {
	appCfg, identity, err := u.exchangeMiniAppIdentity(ctx, target, input.Provider, input.Code, input.AppID)
	if err != nil {
		return nil, err
	}
	if err := u.repo.BindOAuthToUser(ctx, target.ID, userID, model.OAuthBindInput{
		Provider:   appCfg.Provider,
		AppType:    appCfg.AppType,
		SubjectID:  appCfg.SubjectID,
		OAuthAppID: appCfg.OAuthAppID,
		AppID:      appCfg.AppID,
		OpenID:     identity.OpenID,
		UnionID:    identity.UnionID,
		Nickname:   identity.Nickname,
		IP:         input.IP,
	}); err != nil {
		return nil, err
	}
	u.cacheMiniSessionKey(ctx, target.ID, userID, appCfg.OAuthAppID, identity.SessionKey)
	return u.repo.ListUserBindings(ctx, target.ID, userID)
}

// Unbind 解绑当前用户指定的第三方平台账号，内置防死号安全保护。
func (u *OAuthUsecase) Unbind(ctx context.Context, target model.ProductTarget, userID int, providerCode, ip string) ([]model.UserOAuthBindingSummary, error) {
	provider, ok := sharedmodel.ParseOAuthProviderCode(providerCode)
	if !ok {
		return nil, model.NewError(model.ErrorInvalid, "INVALID_OAUTH_PROVIDER", "不支持的第三方平台")
	}
	if err := u.repo.UnbindOAuthFromUser(ctx, target.ID, userID, provider, ip); err != nil {
		return nil, err
	}
	return u.repo.ListUserBindings(ctx, target.ID, userID)
}

// buildAuthorizeURL 校验产品配置并构造网页扫码或微信公众号 H5 授权跳转链接与一次性 state。
func (u *OAuthUsecase) buildAuthorizeURL(
	ctx context.Context,
	target model.ProductTarget,
	input model.OAuthAuthorizeInput,
	scene string,
	userID int,
) (model.OAuthAuthorizeResult, error) {
	provider, ok := sharedmodel.ParseOAuthProviderCode(input.Provider)
	if !ok {
		return model.OAuthAuthorizeResult{}, model.NewError(model.ErrorInvalid, "INVALID_OAUTH_PROVIDER", "不支持的第三方平台")
	}
	appType := sharedmodel.OAuthAppTypeWeb
	if strings.TrimSpace(input.AppType) != "" {
		parsedType, valid := sharedmodel.ParseOAuthAppTypeCode(input.AppType)
		if !valid || (parsedType != sharedmodel.OAuthAppTypeWeb && parsedType != sharedmodel.OAuthAppTypeMP) {
			return model.OAuthAuthorizeResult{}, model.NewError(model.ErrorInvalid, "INVALID_OAUTH_APP_TYPE", "网页授权仅支持 web 或 mp 形态")
		}
		appType = parsedType
	}
	if !sharedmodel.IsSupportedOAuthAppType(provider, appType) {
		return model.OAuthAuthorizeResult{}, model.NewError(model.ErrorInvalid, "OAUTH_APP_TYPE_UNSUPPORTED", "该平台暂不支持此终端形态授权")
	}
	scope := strings.TrimSpace(input.Scope)
	if scope != "" && !sharedmodel.IsValidWeChatMPScope(scope) {
		return model.OAuthAuthorizeResult{}, model.NewError(model.ErrorInvalid, "INVALID_OAUTH_SCOPE", "公众号授权模式仅支持 snsapi_userinfo 或 snsapi_base")
	}
	appCfg, err := u.resolveProductApp(ctx, target.ID, provider, appType, input.AppID)
	if err != nil {
		return model.OAuthAuthorizeResult{}, err
	}
	creds, err := u.registry.BuildCredentials(appCfg.Provider, appCfg.AppType, appCfg.AppID, appCfg.Config, target.Key)
	if err != nil {
		return model.OAuthAuthorizeResult{}, model.WrapError(model.ErrorInternal, "OAUTH_CONFIG_INVALID", "第三方应用密钥配置无效", err)
	}
	state, err := generateOAuthState()
	if err != nil {
		return model.OAuthAuthorizeResult{}, model.WrapError(model.ErrorInternal, "OAUTH_STATE_FAILED", "生成授权状态码失败", err)
	}
	ttl := u.stateTTL()
	if err := u.store.SaveState(ctx, state, redisx.OAuthStatePayload{
		ProductID:  target.ID,
		Provider:   provider,
		AppType:    appType,
		OAuthAppID: appCfg.OAuthAppID,
		Scene:      scene,
		UserID:     userID,
		DeviceCode: strings.TrimSpace(input.DeviceCode),
		Scope:      scope,
	}, ttl); err != nil {
		return model.OAuthAuthorizeResult{}, model.NewError(model.ErrorUnavailable, "OAUTH_STATE_UNAVAILABLE", "授权状态服务暂不可用，请稍后重试")
	}
	sdkProvider, err := u.registry.Provider(provider)
	if err != nil {
		return model.OAuthAuthorizeResult{}, model.NewError(model.ErrorInvalid, "INVALID_OAUTH_PROVIDER", "不支持的第三方平台")
	}
	authURL, err := sdkProvider.BuildAuthURL(ctx, oauthx.AuthURLRequest{
		Credentials: creds,
		State:       state,
		Scope:       scope,
	})
	if err != nil {
		return model.OAuthAuthorizeResult{}, model.WrapError(model.ErrorInternal, "OAUTH_URL_BUILD_FAILED", "构造第三方授权链接失败", err)
	}
	return model.OAuthAuthorizeResult{
		Provider:      sharedmodel.OAuthProviderCode(provider),
		AppType:       sharedmodel.OAuthAppTypeCode(appType),
		AuthorizeURL:  authURL,
		State:         state,
		ExpireSeconds: int(ttl.Seconds()),
	}, nil
}

type verifyCallbackInput struct {
	Code           string
	State          string
	DeviceCode     string
	ExpectedScene  string
	ExpectedUserID int
}

// verifyAndExchangeWebCallback 原子消费一次性 state、强校验产品/场景/用户与设备码一致性并调用 SDK 置换第三方用户身份。
func (u *OAuthUsecase) verifyAndExchangeWebCallback(
	ctx context.Context,
	target model.ProductTarget,
	input verifyCallbackInput,
) (redisx.OAuthStatePayload, model.ProductOAuthConfigItem, oauthx.Identity, error) {
	trimmedCode := strings.TrimSpace(input.Code)
	trimmedState := strings.TrimSpace(input.State)
	if trimmedCode == "" || trimmedState == "" {
		return redisx.OAuthStatePayload{}, model.ProductOAuthConfigItem{}, oauthx.Identity{}, model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "授权码 code 与 state 不能为空")
	}
	payload, found, err := u.store.ConsumeState(ctx, trimmedState)
	if err != nil {
		return redisx.OAuthStatePayload{}, model.ProductOAuthConfigItem{}, oauthx.Identity{}, model.NewError(model.ErrorUnavailable, "OAUTH_STATE_UNAVAILABLE", "授权状态校验服务暂不可用")
	}
	reqDevice := strings.TrimSpace(input.DeviceCode)
	deviceMismatch := payload.DeviceCode != "" && reqDevice != "" && payload.DeviceCode != reqDevice
	if !found || payload.ProductID != target.ID || payload.Scene != input.ExpectedScene || (input.ExpectedUserID > 0 && payload.UserID != input.ExpectedUserID) || deviceMismatch {
		return redisx.OAuthStatePayload{}, model.ProductOAuthConfigItem{}, oauthx.Identity{}, model.NewError(model.ErrorUnauthorized, "INVALID_OAUTH_STATE", "授权状态已过期或无效，请重新发起授权")
	}
	appCfg, err := u.findProductAppByID(ctx, target.ID, payload.OAuthAppID)
	if err != nil {
		return redisx.OAuthStatePayload{}, model.ProductOAuthConfigItem{}, oauthx.Identity{}, err
	}
	creds, err := u.registry.BuildCredentials(appCfg.Provider, appCfg.AppType, appCfg.AppID, appCfg.Config, target.Key)
	if err != nil {
		return redisx.OAuthStatePayload{}, model.ProductOAuthConfigItem{}, oauthx.Identity{}, model.WrapError(model.ErrorInternal, "OAUTH_CONFIG_INVALID", "第三方应用密钥配置无效", err)
	}
	sdkProvider, err := u.registry.Provider(appCfg.Provider)
	if err != nil {
		return redisx.OAuthStatePayload{}, model.ProductOAuthConfigItem{}, oauthx.Identity{}, model.NewError(model.ErrorInvalid, "INVALID_OAUTH_PROVIDER", "不支持的第三方平台")
	}
	identity, err := sdkProvider.ExchangeCode(ctx, oauthx.ExchangeCodeRequest{
		Credentials: creds,
		Code:        trimmedCode,
		Scope:       payload.Scope,
	})
	if err != nil {
		return redisx.OAuthStatePayload{}, model.ProductOAuthConfigItem{}, oauthx.Identity{}, mapOAuthExchangeError(err)
	}
	return payload, appCfg, identity, nil
}

// exchangeMiniAppIdentity 解析小程序配置并调用 Code2Session 置换第三方 OpenID 与 UnionID。
func (u *OAuthUsecase) exchangeMiniAppIdentity(
	ctx context.Context,
	target model.ProductTarget,
	providerCode string,
	code string,
	requestedAppID string,
) (model.ProductOAuthConfigItem, oauthx.Identity, error) {
	provider, ok := sharedmodel.ParseOAuthProviderCode(providerCode)
	if !ok {
		return model.ProductOAuthConfigItem{}, oauthx.Identity{}, model.NewError(model.ErrorInvalid, "INVALID_OAUTH_PROVIDER", "不支持的第三方平台")
	}
	trimmedCode := strings.TrimSpace(code)
	if trimmedCode == "" {
		return model.ProductOAuthConfigItem{}, oauthx.Identity{}, model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "小程序登录凭证 code 不能为空")
	}
	appCfg, err := u.resolveProductApp(ctx, target.ID, provider, sharedmodel.OAuthAppTypeMiniApp, requestedAppID)
	if err != nil {
		return model.ProductOAuthConfigItem{}, oauthx.Identity{}, err
	}
	creds, err := u.registry.BuildCredentials(appCfg.Provider, appCfg.AppType, appCfg.AppID, appCfg.Config, target.Key)
	if err != nil {
		return model.ProductOAuthConfigItem{}, oauthx.Identity{}, model.WrapError(model.ErrorInternal, "OAUTH_CONFIG_INVALID", "第三方应用密钥配置无效", err)
	}
	sdkProvider, err := u.registry.Provider(appCfg.Provider)
	if err != nil {
		return model.ProductOAuthConfigItem{}, oauthx.Identity{}, model.NewError(model.ErrorInvalid, "INVALID_OAUTH_PROVIDER", "不支持的第三方平台")
	}
	identity, err := sdkProvider.ExchangeMiniCode(ctx, oauthx.MiniCodeRequest{
		Credentials: creds,
		Code:        trimmedCode,
	})
	if err != nil {
		return model.ProductOAuthConfigItem{}, oauthx.Identity{}, mapOAuthExchangeError(err)
	}
	return appCfg, identity, nil
}

// resolveProductApp 按平台、终端形态与可选第三方 AppID 路由当前产品已启用的第三方应用配置。
func (u *OAuthUsecase) resolveProductApp(
	ctx context.Context,
	productID int,
	provider int,
	appType int,
	requestedAppID string,
) (model.ProductOAuthConfigItem, error) {
	apps, err := u.repo.ListEnabledProductApps(ctx, productID)
	if err != nil {
		return model.ProductOAuthConfigItem{}, err
	}
	trimmedAppID := strings.TrimSpace(requestedAppID)
	var fallback *model.ProductOAuthConfigItem
	for i := range apps {
		item := apps[i]
		if item.Provider != provider || item.AppType != appType {
			continue
		}
		if trimmedAppID != "" {
			if item.AppID == trimmedAppID {
				return item, nil
			}
			continue
		}
		if item.IsDefault {
			return item, nil
		}
		if fallback == nil {
			copyItem := item
			fallback = &copyItem
		}
	}
	if fallback != nil {
		return *fallback, nil
	}
	return model.ProductOAuthConfigItem{}, model.NewError(model.ErrorNotFound, "OAUTH_APP_NOT_CONFIGURED", "当前产品未启用对应的第三方登录应用配置")
}

// findProductAppByID 按主键在当前产品已启用列表中定位回调对应的第三方应用配置。
func (u *OAuthUsecase) findProductAppByID(ctx context.Context, productID, oauthAppID int) (model.ProductOAuthConfigItem, error) {
	apps, err := u.repo.ListEnabledProductApps(ctx, productID)
	if err != nil {
		return model.ProductOAuthConfigItem{}, err
	}
	for _, item := range apps {
		if item.OAuthAppID == oauthAppID {
			return item, nil
		}
	}
	return model.ProductOAuthConfigItem{}, model.NewError(model.ErrorNotFound, "OAUTH_APP_NOT_CONFIGURED", "当前产品已停用该第三方登录应用")
}

// cacheMiniSessionKey 将微信小程序换取的 session_key 加密存入后端 Redis 短期缓存，绝不下发前端。
func (u *OAuthUsecase) cacheMiniSessionKey(ctx context.Context, productID, userID, oauthAppID int, sessionKey string) {
	if strings.TrimSpace(sessionKey) == "" || u.store == nil || u.registry == nil || u.registry.Cipher() == nil {
		return
	}
	encrypted, err := u.registry.Cipher().Encrypt(sessionKey)
	if err != nil {
		return
	}
	ttl := 2 * time.Hour
	if u.cfg != nil && u.cfg.OAuth.SessionKeyTTL > 0 {
		ttl = u.cfg.OAuth.SessionKeyTTL
	}
	_ = u.store.SaveMiniSession(ctx, productID, userID, oauthAppID, encrypted, ttl)
}

// stateTTL 返回配置的网页授权 state 票据有效期，未配置时默认 5 分钟。
func (u *OAuthUsecase) stateTTL() time.Duration {
	if u.cfg != nil && u.cfg.OAuth.StateTTL > 0 {
		return u.cfg.OAuth.StateTTL
	}
	return 5 * time.Minute
}

// generateOAuthState 生成 48 位随机十六进制防重放 state 票据。
func generateOAuthState() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// mapOAuthExchangeError 将第三方 SDK 换票错误映射为清晰的领域错误码。
func mapOAuthExchangeError(err error) error {
	if errors.Is(err, oauthx.ErrInvalidOAuthCode) {
		return model.NewError(model.ErrorUnauthorized, "INVALID_OAUTH_CODE", "第三方授权凭证无效或已过期，请重新授权")
	}
	if errors.Is(err, oauthx.ErrUnsupportedProvider) {
		return model.NewError(model.ErrorInvalid, "OAUTH_APP_TYPE_UNSUPPORTED", "该平台暂不支持此终端形态授权")
	}
	return model.NewError(model.ErrorUnavailable, "OAUTH_UPSTREAM_UNAVAILABLE", "第三方开放平台服务暂不可用，请稍后重试")
}
