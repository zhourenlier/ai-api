package oauthx

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/wire"
	"project.com/conf"
	sharedmodel "project.com/model"
)

var (
	// ErrUnsupportedProvider 表示请求的第三方平台或终端形态尚未接入 SDK。
	ErrUnsupportedProvider = errors.New("unsupported oauth provider or app type")
	// ErrInvalidOAuthCode 表示第三方平台拒绝了授权码或临时登录凭证（过期、伪造或已使用）。
	ErrInvalidOAuthCode = errors.New("invalid oauth code")
	// ErrUpstreamUnavailable 表示调用第三方开放平台接口超时或上游服务异常。
	ErrUpstreamUnavailable = errors.New("oauth upstream unavailable")
)

// AppCredentials 封装单次调用第三方平台 SDK 所需的已解密凭证与差异化配置。
type AppCredentials struct {
	Provider       int
	AppType        int
	AppID          string
	AppSecret      string
	RedirectURI    string
	Scopes         []string
	MPAuthScope    string
	UnionIDEnabled bool
}

// AuthURLRequest 描述构造网页扫码或公众号 H5 授权跳转链接的输入参数。
type AuthURLRequest struct {
	Credentials AppCredentials
	State       string
	Scope       string
}

// ExchangeCodeRequest 描述使用网页授权码置换第三方用户身份的输入参数。
type ExchangeCodeRequest struct {
	Credentials AppCredentials
	Code        string
	Scope       string
}

// MiniCodeRequest 描述使用小程序/小游戏临时登录凭证换取身份的输入参数。
type MiniCodeRequest struct {
	Credentials AppCredentials
	Code        string
}

// Identity 表示各第三方平台统一归约后的用户身份与公开资料。
type Identity struct {
	Provider   int
	AppType    int
	AppID      string
	OpenID     string
	UnionID    string
	Nickname   string
	Avatar     string
	SessionKey string
}

// Provider 定义单个第三方开放平台 SDK 适配器的标准接口。
type Provider interface {
	// BuildAuthURL 构造 PC 网站扫码或公众号 H5 网页授权跳转地址。
	BuildAuthURL(ctx context.Context, req AuthURLRequest) (string, error)
	// ExchangeCode 使用网页授权回调 code 换取第三方用户 OpenID、UnionID 与公开资料。
	ExchangeCode(ctx context.Context, req ExchangeCodeRequest) (Identity, error)
	// ExchangeMiniCode 使用小程序/小游戏端内 login() 返回的 code 换取 OpenID、UnionID 与 session_key。
	ExchangeMiniCode(ctx context.Context, req MiniCodeRequest) (Identity, error)
}

// Registry 统一注册并按平台分发第三方登录 SDK 适配器，同时持有密钥加解密器与全局 URL 变量表。
type Registry struct {
	cipher    *SecretCipher
	urlVars   map[string]string
	providers map[int]Provider
}

// NewRegistry 基于全局配置初始化四平台 SDK 适配器、AES-256-GCM 密钥加解密器与 url_vars 变量表。
func NewRegistry(cfg *conf.Configs) (*Registry, error) {
	if cfg == nil {
		return nil, errors.New("configs is required for oauth registry")
	}
	cipher, err := NewSecretCipher(cfg.OAuth.EffectiveSecretKey(cfg.JwtAuth.Key))
	if err != nil {
		return nil, err
	}
	timeout := cfg.OAuth.HTTPTimeout
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	httpClient := &http.Client{Timeout: timeout}
	return &Registry{
		cipher:  cipher,
		urlVars: cfg.URLVars,
		providers: map[int]Provider{
			sharedmodel.OAuthProviderWeChat:   NewWeChatProvider(httpClient),
			sharedmodel.OAuthProviderQQ:       NewQQProvider(httpClient),
			sharedmodel.OAuthProviderDouyin:   NewDouyinProvider(timeout),
			sharedmodel.OAuthProviderKuaishou: NewKuaishouProvider(httpClient),
		},
	}, nil
}

// Cipher 返回用于加解密数据库 AppSecret 与 Redis session_key 的加解密器。
func (r *Registry) Cipher() *SecretCipher {
	if r == nil {
		return nil
	}
	return r.cipher
}

// Provider 按平台枚举返回对应的 SDK 适配器。
func (r *Registry) Provider(provider int) (Provider, error) {
	if r == nil {
		return nil, ErrUnsupportedProvider
	}
	p, ok := r.providers[provider]
	if !ok {
		return nil, fmt.Errorf("%w: provider=%d", ErrUnsupportedProvider, provider)
	}
	return p, nil
}

// Register 允许测试或扩展场景覆盖指定平台的 SDK 适配器实现。
func (r *Registry) Register(provider int, impl Provider) {
	if r == nil || impl == nil {
		return
	}
	if r.providers == nil {
		r.providers = make(map[int]Provider)
	}
	r.providers[provider] = impl
}

// BuildCredentials 将主库存储的 OAuthAppConfig 密文解密并组装为可直接传给 SDK 的 AppCredentials。
func (r *Registry) BuildCredentials(
	provider int,
	appType int,
	appID string,
	cfg sharedmodel.OAuthAppConfig,
	productKey string,
) (AppCredentials, error) {
	if r == nil || r.cipher == nil {
		return AppCredentials{}, errors.New("oauth registry cipher unavailable")
	}
	secret, err := r.cipher.Decrypt(cfg.SecretCipher)
	if err != nil {
		return AppCredentials{}, fmt.Errorf("decrypt oauth app secret: %w", err)
	}
	redirectURI := strings.TrimSpace(cfg.RedirectURI)
	if redirectURI != "" {
		runtimeVars := map[string]string{}
		if productKey != "" {
			runtimeVars["product_key"] = productKey
		}
		resolvedURI, resolveErr := conf.ResolveURLTemplate(redirectURI, r.urlVars, runtimeVars)
		if resolveErr != nil {
			return AppCredentials{}, fmt.Errorf("resolve oauth redirect_uri: %w", resolveErr)
		}
		redirectURI = resolvedURI
	}
	unionEnabled := true
	if cfg.UnionIDEnabled != nil {
		unionEnabled = *cfg.UnionIDEnabled
	}
	mpScope := strings.TrimSpace(cfg.MPAuthScope)
	if !sharedmodel.IsValidWeChatMPScope(mpScope) {
		mpScope = sharedmodel.OAuthWeChatMPScopeUserInfo
	}
	return AppCredentials{
		Provider:       provider,
		AppType:        appType,
		AppID:          strings.TrimSpace(appID),
		AppSecret:      secret,
		RedirectURI:    redirectURI,
		Scopes:         cfg.Scopes,
		MPAuthScope:    mpScope,
		UnionIDEnabled: unionEnabled,
	}, nil
}

// ProviderSet 导出第三方登录注册表供 Wire 依赖注入使用。
var ProviderSet = wire.NewSet(NewRegistry)
