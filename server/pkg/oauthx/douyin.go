package oauthx

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	credential "github.com/bytedance/douyin-openapi-credential-go/client"
	dyclient "github.com/bytedance/douyin-openapi-sdk-go/client"
	sharedmodel "project.com/model"
)

const douyinAuthEndpoint = "https://open.douyin.com/platform/oauth/connect/"

// DouyinProvider 基于字节官方 douyin-openapi-sdk-go 封装抖音开放平台 PC 网站扫码登录。
type DouyinProvider struct {
	timeout time.Duration
}

// NewDouyinProvider 创建抖音开放平台 OAuth 适配器实例。
func NewDouyinProvider(timeout time.Duration) *DouyinProvider {
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	return &DouyinProvider{timeout: timeout}
}

// BuildAuthURL 构造抖音开放平台 PC 扫码授权链接。
func (p *DouyinProvider) BuildAuthURL(_ context.Context, req AuthURLRequest) (string, error) {
	creds := req.Credentials
	if creds.AppType != sharedmodel.OAuthAppTypeWeb {
		return "", fmt.Errorf("%w: douyin appType=%d", ErrUnsupportedProvider, creds.AppType)
	}
	if creds.RedirectURI == "" {
		return "", fmt.Errorf("douyin redirect_uri is required")
	}
	scopes := creds.Scopes
	if len(scopes) == 0 {
		scopes = []string{"user_info"}
	}
	params := url.Values{}
	params.Set("client_key", creds.AppID)
	params.Set("response_type", "code")
	params.Set("scope", strings.Join(scopes, ","))
	params.Set("redirect_uri", creds.RedirectURI)
	params.Set("state", req.State)
	return douyinAuthEndpoint + "?" + params.Encode(), nil
}

// ExchangeCode 使用字节官方 SDK 置换抖音 AccessToken、OpenID、UnionID 及公开昵称头像，并强制受 ctx 与超时控制保护。
func (p *DouyinProvider) ExchangeCode(ctx context.Context, req ExchangeCodeRequest) (Identity, error) {
	creds := req.Credentials
	if creds.AppType != sharedmodel.OAuthAppTypeWeb {
		return Identity{}, fmt.Errorf("%w: douyin appType=%d", ErrUnsupportedProvider, creds.AppType)
	}
	callCtx, cancel := withCallTimeout(ctx, p.timeout)
	defer cancel()

	type exchangeOutcome struct {
		identity Identity
		err      error
	}
	done := make(chan exchangeOutcome, 1)
	go func() {
		id, err := p.exchangeCodeSync(creds, strings.TrimSpace(req.Code))
		done <- exchangeOutcome{identity: id, err: err}
	}()

	select {
	case <-callCtx.Done():
		return Identity{}, fmt.Errorf("%w: douyin oauth exchange timeout: %v", ErrUpstreamUnavailable, callCtx.Err())
	case res := <-done:
		return res.identity, res.err
	}
}

// exchangeCodeSync 同步调用字节官方 SDK 完成换票与用户信息拉取。
func (p *DouyinProvider) exchangeCodeSync(creds AppCredentials, code string) (Identity, error) {
	cfg := new(credential.Config).
		SetClientKey(creds.AppID).
		SetClientSecret(creds.AppSecret)
	sdkClient, err := dyclient.NewClient(cfg)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: init douyin sdk client: %v", ErrUpstreamUnavailable, err)
	}

	tokenReq := new(dyclient.OauthAccessTokenRequest).
		SetClientKey(creds.AppID).
		SetClientSecret(creds.AppSecret).
		SetCode(code).
		SetGrantType("authorization_code")
	tokenResp, err := sdkClient.OauthAccessToken(tokenReq)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: douyin oauth access_token failed: %v", ErrUpstreamUnavailable, err)
	}
	if tokenResp == nil || tokenResp.Data == nil {
		return Identity{}, fmt.Errorf("%w: douyin empty token response", ErrInvalidOAuthCode)
	}
	if tokenResp.Data.ErrorCode != nil && *tokenResp.Data.ErrorCode != 0 {
		return Identity{}, fmt.Errorf("%w: douyin error_code=%d desc=%s", ErrInvalidOAuthCode, *tokenResp.Data.ErrorCode, derefStr(tokenResp.Data.Description))
	}
	openID := strings.TrimSpace(derefStr(tokenResp.Data.OpenId))
	accessToken := strings.TrimSpace(derefStr(tokenResp.Data.AccessToken))
	if openID == "" || accessToken == "" {
		return Identity{}, fmt.Errorf("%w: douyin missing open_id or access_token", ErrInvalidOAuthCode)
	}

	identity := Identity{
		Provider: sharedmodel.OAuthProviderDouyin,
		AppType:  creds.AppType,
		AppID:    creds.AppID,
		OpenID:   openID,
	}
	infoReq := new(dyclient.OauthUserinfoRequest).
		SetOpenId(openID).
		SetAccessToken(accessToken)
	infoResp, err := sdkClient.OauthUserinfo(infoReq)
	if err == nil && infoResp != nil && infoResp.Data != nil {
		identity.UnionID = strings.TrimSpace(derefStr(infoResp.Data.UnionId))
		identity.Nickname = strings.TrimSpace(derefStr(infoResp.Data.Nickname))
		identity.Avatar = strings.TrimSpace(derefStr(infoResp.Data.Avatar))
	}
	return identity, nil
}

// ExchangeMiniCode 预留抖音小程序/抖音小游戏登录扩展入口。
func (p *DouyinProvider) ExchangeMiniCode(_ context.Context, req MiniCodeRequest) (Identity, error) {
	return Identity{}, fmt.Errorf("%w: douyin miniapp appType=%d", ErrUnsupportedProvider, req.Credentials.AppType)
}

// derefStr 安全解引用可选字符串指针，空指针返回空串。
func derefStr(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
