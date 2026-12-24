package oauthx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/oauth2"
	sharedmodel "project.com/model"
)

const (
	kuaishouAuthEndpoint     = "https://open.kuaishou.com/oauth2/connect"
	kuaishouTokenEndpoint    = "https://open.kuaishou.com/oauth2/access_token"
	kuaishouUserInfoEndpoint = "https://open.kuaishou.com/openapi/user_info"
)

// KuaishouProvider 基于 golang.org/x/oauth2 封装快手开放平台 PC 网站扫码登录。
type KuaishouProvider struct {
	httpClient *http.Client
}

// NewKuaishouProvider 创建快手 OAuth 适配器实例。
func NewKuaishouProvider(httpClient *http.Client) *KuaishouProvider {
	return &KuaishouProvider{httpClient: httpClient}
}

// BuildAuthURL 构造快手开放平台 PC 扫码授权链接（固定附带 ua=pc 触发二维码扫码页）。
func (p *KuaishouProvider) BuildAuthURL(_ context.Context, req AuthURLRequest) (string, error) {
	creds := req.Credentials
	if creds.AppType != sharedmodel.OAuthAppTypeWeb {
		return "", fmt.Errorf("%w: kuaishou appType=%d", ErrUnsupportedProvider, creds.AppType)
	}
	if creds.RedirectURI == "" {
		return "", fmt.Errorf("kuaishou redirect_uri is required")
	}
	scopes := creds.Scopes
	if len(scopes) == 0 {
		scopes = []string{"user_info"}
	}
	cfg := &oauth2.Config{
		ClientID:    creds.AppID,
		RedirectURL: creds.RedirectURI,
		Scopes:      scopes,
		Endpoint: oauth2.Endpoint{
			AuthURL:  kuaishouAuthEndpoint,
			TokenURL: kuaishouTokenEndpoint,
		},
	}
	return cfg.AuthCodeURL(
		req.State,
		oauth2.SetAuthURLParam("app_id", creds.AppID),
		oauth2.SetAuthURLParam("ua", "pc"),
	), nil
}

type kuaishouTokenResponse struct {
	Result      int    `json:"result"`
	ErrorMsg    string `json:"error_msg"`
	AccessToken string `json:"access_token"`
	OpenID      string `json:"open_id"`
}

// ExchangeCode 使用快手授权回调 code 换取 AccessToken、OpenID 及公开昵称头像。
func (p *KuaishouProvider) ExchangeCode(ctx context.Context, req ExchangeCodeRequest) (Identity, error) {
	creds := req.Credentials
	if creds.AppType != sharedmodel.OAuthAppTypeWeb {
		return Identity{}, fmt.Errorf("%w: kuaishou appType=%d", ErrUnsupportedProvider, creds.AppType)
	}
	params := url.Values{}
	params.Set("app_id", creds.AppID)
	params.Set("app_secret", creds.AppSecret)
	params.Set("code", strings.TrimSpace(req.Code))
	params.Set("grant_type", "authorization_code")

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, kuaishouTokenEndpoint+"?"+params.Encode(), nil)
	if err != nil {
		return Identity{}, err
	}
	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: kuaishou token request failed: %v", ErrUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	var tokenResp kuaishouTokenResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&tokenResp); err != nil {
		return Identity{}, fmt.Errorf("%w: decode kuaishou token response: %v", ErrUpstreamUnavailable, err)
	}
	if tokenResp.Result != 1 || strings.TrimSpace(tokenResp.OpenID) == "" {
		return Identity{}, fmt.Errorf("%w: kuaishou result=%d msg=%s", ErrInvalidOAuthCode, tokenResp.Result, tokenResp.ErrorMsg)
	}
	nickname, avatar := p.fetchUserInfo(ctx, creds.AppID, tokenResp.AccessToken)
	return Identity{
		Provider: sharedmodel.OAuthProviderKuaishou,
		AppType:  creds.AppType,
		AppID:    creds.AppID,
		OpenID:   strings.TrimSpace(tokenResp.OpenID),
		Nickname: nickname,
		Avatar:   avatar,
	}, nil
}

// ExchangeMiniCode 预留快手小程序/小游戏登录扩展入口。
func (p *KuaishouProvider) ExchangeMiniCode(_ context.Context, req MiniCodeRequest) (Identity, error) {
	return Identity{}, fmt.Errorf("%w: kuaishou miniapp appType=%d", ErrUnsupportedProvider, req.Credentials.AppType)
}

type kuaishouUserInfoResponse struct {
	Result   int `json:"result"`
	UserInfo struct {
		Name string `json:"name"`
		Head string `json:"head"`
	} `json:"user_info"`
}

// fetchUserInfo 调用快手 /openapi/user_info 获取公开昵称与头像，失败时不阻断登录。
func (p *KuaishouProvider) fetchUserInfo(ctx context.Context, appID, accessToken string) (string, string) {
	params := url.Values{}
	params.Set("app_id", appID)
	params.Set("access_token", accessToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, kuaishouUserInfoEndpoint+"?"+params.Encode(), nil)
	if err != nil {
		return "", ""
	}
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", ""
	}
	defer func() { _ = resp.Body.Close() }()
	var parsed kuaishouUserInfoResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&parsed); err != nil || parsed.Result != 1 {
		return "", ""
	}
	return strings.TrimSpace(parsed.UserInfo.Name), strings.TrimSpace(parsed.UserInfo.Head)
}
