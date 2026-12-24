package oauthx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/silenceper/wechat/v2"
	"github.com/silenceper/wechat/v2/cache"
	miniConfig "github.com/silenceper/wechat/v2/miniprogram/config"
	offConfig "github.com/silenceper/wechat/v2/officialaccount/config"
	sharedmodel "project.com/model"
)

// WeChatProvider 基于 silenceper/wechat/v2 封装微信 PC 网站扫码、微信公众号 H5 网页授权及微信小程序登录。
type WeChatProvider struct {
	timeout  time.Duration
	memCache cache.Cache
}

// NewWeChatProvider 创建微信全生态 OAuth 适配器实例，强制继承配置的出站请求超时。
func NewWeChatProvider(httpClient *http.Client) *WeChatProvider {
	timeout := 8 * time.Second
	if httpClient != nil && httpClient.Timeout > 0 {
		timeout = httpClient.Timeout
	}
	return &WeChatProvider{
		timeout:  timeout,
		memCache: cache.NewMemory(),
	}
}

// BuildAuthURL 构造微信 PC 网站扫码（qrconnect）或微信公众号内 H5（oauth2/authorize）跳转链接。
func (p *WeChatProvider) BuildAuthURL(_ context.Context, req AuthURLRequest) (string, error) {
	creds := req.Credentials
	if creds.RedirectURI == "" {
		return "", fmt.Errorf("wechat redirect_uri is required")
	}
	wc := wechat.NewWechat()
	oa := wc.GetOfficialAccount(&offConfig.Config{
		AppID:     creds.AppID,
		AppSecret: creds.AppSecret,
		Cache:     p.memCache,
	})
	switch creds.AppType {
	case sharedmodel.OAuthAppTypeWeb:
		scope := "snsapi_login"
		if len(creds.Scopes) > 0 && strings.TrimSpace(creds.Scopes[0]) != "" {
			scope = strings.TrimSpace(creds.Scopes[0])
		}
		return oa.GetOauth().GetWebAppRedirectURL(creds.RedirectURI, scope, req.State)
	case sharedmodel.OAuthAppTypeMP:
		scope := strings.TrimSpace(req.Scope)
		if !sharedmodel.IsValidWeChatMPScope(scope) {
			scope = creds.MPAuthScope
		}
		if !sharedmodel.IsValidWeChatMPScope(scope) {
			scope = sharedmodel.OAuthWeChatMPScopeUserInfo
		}
		return oa.GetOauth().GetRedirectURL(creds.RedirectURI, scope, req.State)
	default:
		return "", fmt.Errorf("%w: wechat web auth appType=%d", ErrUnsupportedProvider, creds.AppType)
	}
}

// ExchangeCode 使用微信网页授权回调 code 换取 OpenID、UnionID 与昵称头像；公众号 snsapi_base 静默模式跳过 UserInfo 调用避免 48001。
func (p *WeChatProvider) ExchangeCode(ctx context.Context, req ExchangeCodeRequest) (Identity, error) {
	creds := req.Credentials
	if creds.AppType != sharedmodel.OAuthAppTypeWeb && creds.AppType != sharedmodel.OAuthAppTypeMP {
		return Identity{}, fmt.Errorf("%w: wechat exchange appType=%d", ErrUnsupportedProvider, creds.AppType)
	}
	callCtx, cancel := withCallTimeout(ctx, p.timeout)
	defer cancel()

	wc := wechat.NewWechat()
	oa := wc.GetOfficialAccount(&offConfig.Config{
		AppID:     creds.AppID,
		AppSecret: creds.AppSecret,
		Cache:     p.memCache,
	})
	tokenResp, err := oa.GetOauth().GetUserAccessTokenContext(callCtx, strings.TrimSpace(req.Code))
	if err != nil {
		return Identity{}, classifyWeChatError("access_token", err)
	}
	if strings.TrimSpace(tokenResp.OpenID) == "" {
		return Identity{}, fmt.Errorf("%w: wechat empty openid", ErrInvalidOAuthCode)
	}
	identity := Identity{
		Provider: sharedmodel.OAuthProviderWeChat,
		AppType:  creds.AppType,
		AppID:    creds.AppID,
		OpenID:   strings.TrimSpace(tokenResp.OpenID),
		UnionID:  strings.TrimSpace(tokenResp.UnionID),
	}
	effectiveScope := strings.TrimSpace(req.Scope)
	if effectiveScope == "" && creds.AppType == sharedmodel.OAuthAppTypeMP {
		effectiveScope = creds.MPAuthScope
	}
	if creds.AppType == sharedmodel.OAuthAppTypeMP && effectiveScope == sharedmodel.OAuthWeChatMPScopeBase {
		return identity, nil
	}
	userInfo, err := oa.GetOauth().GetUserInfoContext(callCtx, tokenResp.AccessToken, tokenResp.OpenID, "zh_CN")
	if err == nil {
		identity.Nickname = strings.TrimSpace(userInfo.Nickname)
		identity.Avatar = strings.TrimSpace(userInfo.HeadImgURL)
		if identity.UnionID == "" && strings.TrimSpace(userInfo.Unionid) != "" {
			identity.UnionID = strings.TrimSpace(userInfo.Unionid)
		}
	}
	return identity, nil
}

// ExchangeMiniCode 使用微信小程序 wx.login() 返回的 code 调用 jscode2session 换取 OpenID、UnionID 与 session_key。
func (p *WeChatProvider) ExchangeMiniCode(ctx context.Context, req MiniCodeRequest) (Identity, error) {
	creds := req.Credentials
	if creds.AppType != sharedmodel.OAuthAppTypeMiniApp && creds.AppType != sharedmodel.OAuthAppTypeMiniGame {
		return Identity{}, fmt.Errorf("%w: wechat miniapp appType=%d", ErrUnsupportedProvider, creds.AppType)
	}
	callCtx, cancel := withCallTimeout(ctx, p.timeout)
	defer cancel()

	wc := wechat.NewWechat()
	mini := wc.GetMiniProgram(&miniConfig.Config{
		AppID:     creds.AppID,
		AppSecret: creds.AppSecret,
		Cache:     p.memCache,
	})
	resp, err := mini.GetAuth().Code2SessionContext(callCtx, strings.TrimSpace(req.Code))
	if err != nil {
		return Identity{}, classifyWeChatError("code2session", err)
	}
	if resp.ErrCode != 0 {
		return Identity{}, fmt.Errorf("%w: wechat errcode=%d errmsg=%s", ErrInvalidOAuthCode, resp.ErrCode, resp.ErrMsg)
	}
	if strings.TrimSpace(resp.OpenID) == "" {
		return Identity{}, fmt.Errorf("%w: wechat code2session empty openid", ErrInvalidOAuthCode)
	}
	return Identity{
		Provider:   sharedmodel.OAuthProviderWeChat,
		AppType:    creds.AppType,
		AppID:      creds.AppID,
		OpenID:     strings.TrimSpace(resp.OpenID),
		UnionID:    strings.TrimSpace(resp.UnionID),
		SessionKey: strings.TrimSpace(resp.SessionKey),
	}, nil
}

// withCallTimeout 为第三方 SDK 调用派生带硬超时的子 Context，防止底层默认 HTTPClient 无超时挂起。
func withCallTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	return context.WithTimeout(ctx, timeout)
}

// classifyWeChatError 精准区分网络/超时故障（映射 503）与微信业务票据错误（映射 401）。
func classifyWeChatError(action string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return fmt.Errorf("%w: wechat %s timeout: %v", ErrUpstreamUnavailable, action, err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return fmt.Errorf("%w: wechat %s network error: %v", ErrUpstreamUnavailable, action, err)
	}
	return fmt.Errorf("%w: wechat %s failed: %v", ErrInvalidOAuthCode, action, err)
}
