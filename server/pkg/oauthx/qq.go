package oauthx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/oauth2"
	sharedmodel "project.com/model"
)

const (
	qqAuthEndpoint     = "https://graph.qq.com/oauth2.0/authorize"
	qqTokenEndpoint    = "https://graph.qq.com/oauth2.0/token"
	qqMeEndpoint       = "https://graph.qq.com/oauth2.0/me"
	qqUserInfoEndpoint = "https://graph.qq.com/user/get_user_info"
)

// QQProvider 基于 golang.org/x/oauth2 封装 QQ 互联 PC 扫码登录，内置 100048 未开通 UnionID 自动无感降级。
type QQProvider struct {
	httpClient *http.Client
}

// NewQQProvider 创建 QQ 互联 OAuth 适配器实例。
func NewQQProvider(httpClient *http.Client) *QQProvider {
	return &QQProvider{httpClient: httpClient}
}

// BuildAuthURL 构造 QQ 互联网站扫码授权链接。
func (p *QQProvider) BuildAuthURL(_ context.Context, req AuthURLRequest) (string, error) {
	creds := req.Credentials
	if creds.AppType != sharedmodel.OAuthAppTypeWeb {
		return "", fmt.Errorf("%w: qq appType=%d", ErrUnsupportedProvider, creds.AppType)
	}
	if creds.RedirectURI == "" {
		return "", fmt.Errorf("qq redirect_uri is required")
	}
	cfg := p.oauthConfig(creds)
	return cfg.AuthCodeURL(req.State), nil
}

// ExchangeCode 使用 QQ 授权回调 code 换取 AccessToken、OpenID/UnionID 及 QQ 昵称头像。
func (p *QQProvider) ExchangeCode(ctx context.Context, req ExchangeCodeRequest) (Identity, error) {
	creds := req.Credentials
	if creds.AppType != sharedmodel.OAuthAppTypeWeb {
		return Identity{}, fmt.Errorf("%w: qq appType=%d", ErrUnsupportedProvider, creds.AppType)
	}
	tokenCtx := context.WithValue(ctx, oauth2.HTTPClient, p.httpClient)
	cfg := p.oauthConfig(creds)
	token, err := cfg.Exchange(tokenCtx, strings.TrimSpace(req.Code), oauth2.SetAuthURLParam("fmt", "json"))
	if err != nil {
		return Identity{}, fmt.Errorf("%w: qq token exchange failed: %v", ErrInvalidOAuthCode, err)
	}
	accessToken := strings.TrimSpace(token.AccessToken)
	if accessToken == "" {
		return Identity{}, fmt.Errorf("%w: qq empty access_token", ErrInvalidOAuthCode)
	}
	openID, unionID, err := p.fetchOpenAndUnionID(ctx, accessToken, creds.UnionIDEnabled)
	if err != nil {
		return Identity{}, err
	}
	nickname, avatar := p.fetchUserInfo(ctx, accessToken, creds.AppID, openID)
	return Identity{
		Provider: sharedmodel.OAuthProviderQQ,
		AppType:  creds.AppType,
		AppID:    creds.AppID,
		OpenID:   openID,
		UnionID:  unionID,
		Nickname: nickname,
		Avatar:   avatar,
	}, nil
}

// ExchangeMiniCode 预留 QQ 小程序/小游戏登录扩展入口。
func (p *QQProvider) ExchangeMiniCode(_ context.Context, req MiniCodeRequest) (Identity, error) {
	return Identity{}, fmt.Errorf("%w: qq miniapp appType=%d", ErrUnsupportedProvider, req.Credentials.AppType)
}

// oauthConfig 基于应用凭证构造标准 oauth2.Config 对象。
func (p *QQProvider) oauthConfig(creds AppCredentials) *oauth2.Config {
	scopes := creds.Scopes
	if len(scopes) == 0 {
		scopes = []string{"get_user_info"}
	}
	return &oauth2.Config{
		ClientID:     creds.AppID,
		ClientSecret: creds.AppSecret,
		RedirectURL:  creds.RedirectURI,
		Scopes:       scopes,
		Endpoint: oauth2.Endpoint{
			AuthURL:  qqAuthEndpoint,
			TokenURL: qqTokenEndpoint,
		},
	}
}

type qqMeResponse struct {
	ClientID         string `json:"client_id"`
	OpenID           string `json:"openid"`
	UnionID          string `json:"unionid"`
	Error            int    `json:"error"`
	ErrorDescription string `json:"error_description"`
}

// fetchOpenAndUnionID 调用 QQ /oauth2.0/me 接口；当开启 UnionID 但应用未过审报 100048 时自动降级重取纯 OpenID。
func (p *QQProvider) fetchOpenAndUnionID(ctx context.Context, accessToken string, requestUnionID bool) (string, string, error) {
	me, err := p.callMeEndpoint(ctx, accessToken, requestUnionID)
	if err != nil {
		return "", "", err
	}
	if me.Error == 100048 && requestUnionID {
		slog.Warn("qq oauth unionid not enabled on open platform, fallback to openid only",
			"error_code", me.Error,
			"error_description", me.ErrorDescription,
		)
		me, err = p.callMeEndpoint(ctx, accessToken, false)
		if err != nil {
			return "", "", err
		}
	}
	if me.Error != 0 {
		return "", "", fmt.Errorf("%w: qq me error=%d desc=%s", ErrInvalidOAuthCode, me.Error, me.ErrorDescription)
	}
	if strings.TrimSpace(me.OpenID) == "" {
		return "", "", fmt.Errorf("%w: qq empty openid", ErrInvalidOAuthCode)
	}
	return strings.TrimSpace(me.OpenID), strings.TrimSpace(me.UnionID), nil
}

// callMeEndpoint 执行单次 QQ /oauth2.0/me 请求并兼容 JSONP 或纯 JSON 响应格式。
func (p *QQProvider) callMeEndpoint(ctx context.Context, accessToken string, unionID bool) (qqMeResponse, error) {
	params := url.Values{}
	params.Set("access_token", accessToken)
	params.Set("fmt", "json")
	if unionID {
		params.Set("unionid", "1")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, qqMeEndpoint+"?"+params.Encode(), nil)
	if err != nil {
		return qqMeResponse{}, err
	}
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return qqMeResponse{}, fmt.Errorf("%w: qq me request failed: %v", ErrUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return qqMeResponse{}, fmt.Errorf("%w: read qq me body: %v", ErrUpstreamUnavailable, err)
	}
	payload := stripJSONP(strings.TrimSpace(string(body)))
	var parsed qqMeResponse
	if err := json.Unmarshal([]byte(payload), &parsed); err != nil {
		return qqMeResponse{}, fmt.Errorf("%w: parse qq me json: %v", ErrUpstreamUnavailable, err)
	}
	return parsed, nil
}

type qqUserInfoResponse struct {
	Ret          int    `json:"ret"`
	Nickname     string `json:"nickname"`
	FigureURLQQ2 string `json:"figureurl_qq_2"`
	FigureURLQQ1 string `json:"figureurl_qq_1"`
}

// fetchUserInfo 拉取 QQ 用户昵称与高清头像，资料接口失败时不阻断登录主流程。
func (p *QQProvider) fetchUserInfo(ctx context.Context, accessToken, appID, openID string) (string, string) {
	params := url.Values{}
	params.Set("access_token", accessToken)
	params.Set("oauth_consumer_key", appID)
	params.Set("openid", openID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, qqUserInfoEndpoint+"?"+params.Encode(), nil)
	if err != nil {
		return "", ""
	}
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", ""
	}
	defer func() { _ = resp.Body.Close() }()
	var parsed qqUserInfoResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&parsed); err != nil || parsed.Ret != 0 {
		return "", ""
	}
	avatar := strings.TrimSpace(parsed.FigureURLQQ2)
	if avatar == "" {
		avatar = strings.TrimSpace(parsed.FigureURLQQ1)
	}
	return strings.TrimSpace(parsed.Nickname), avatar
}

// stripJSONP 剥离 QQ 互联可能返回的 callback( {...} ); 外壳，提取内部纯 JSON 文本。
func stripJSONP(raw string) string {
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start >= 0 && end > start {
		return raw[start : end+1]
	}
	return raw
}
