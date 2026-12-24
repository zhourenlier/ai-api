package model

import "strings"

const (
	// OAuthProviderWeChat 表示微信开放平台/微信公众平台。
	OAuthProviderWeChat = 1
	// OAuthProviderQQ 表示 QQ 互联开放平台。
	OAuthProviderQQ = 2
	// OAuthProviderDouyin 表示抖音开放平台。
	OAuthProviderDouyin = 3
	// OAuthProviderKuaishou 表示快手开放平台。
	OAuthProviderKuaishou = 4

	// OAuthAppTypeWeb 表示 PC 网站扫码登录应用。
	OAuthAppTypeWeb = 1
	// OAuthAppTypeMP 表示微信公众号内 H5 网页授权应用。
	OAuthAppTypeMP = 2
	// OAuthAppTypeNative 预留：原生移动 App（iOS/Android OpenSDK）应用。
	OAuthAppTypeNative = 3
	// OAuthAppTypeMiniApp 表示小程序应用（本期支持微信小程序，预留抖音/快手/QQ 小程序）。
	OAuthAppTypeMiniApp = 4
	// OAuthAppTypeMiniGame 预留：小游戏应用（微信/抖音/快手/QQ 小游戏）。
	OAuthAppTypeMiniGame = 5

	// OAuthStatusDisabled 表示开放平台主体或应用账号已停用。
	OAuthStatusDisabled = 0
	// OAuthStatusEnabled 表示开放平台主体或应用账号处于启用状态。
	OAuthStatusEnabled = 1

	// OAuthSceneLogin 表示未登录态发起第三方登录。
	OAuthSceneLogin = "login"
	// OAuthSceneBind 表示已登录用户在个人中心发起第三方账号绑定。
	OAuthSceneBind = "bind"

	// OAuthWeChatMPScopeUserInfo 表示微信公众号 H5 弹窗授权（可拉取昵称头像与 UnionID）。
	OAuthWeChatMPScopeUserInfo = "snsapi_userinfo"
	// OAuthWeChatMPScopeBase 表示微信公众号 H5 静默无感授权（仅取 OpenID 及同主体 UnionID）。
	OAuthWeChatMPScopeBase = "snsapi_base"
)

// OAuthAppConfig 封装 oauth_apps.config（JSONB）中存储的密钥密文、脱敏掩码与平台差异化配置。
type OAuthAppConfig struct {
	SecretCipher   string         `json:"secretCipher"`
	SecretMasked   string         `json:"secretMasked"`
	RedirectURI    string         `json:"redirectUri,omitempty"`
	Scopes         []string       `json:"scopes,omitempty"`
	MPAuthScope    string         `json:"mpAuthScope,omitempty"`
	UnionIDEnabled *bool          `json:"unionIdEnabled,omitempty"`
	Extra          map[string]any `json:"extra,omitempty"`
}

var oauthProviderCodes = map[int]string{
	OAuthProviderWeChat:   "wechat",
	OAuthProviderQQ:       "qq",
	OAuthProviderDouyin:   "douyin",
	OAuthProviderKuaishou: "kuaishou",
}

var oauthProviderLabels = map[int]string{
	OAuthProviderWeChat:   "微信",
	OAuthProviderQQ:       "QQ",
	OAuthProviderDouyin:   "抖音",
	OAuthProviderKuaishou: "快手",
}

var oauthAppTypeCodes = map[int]string{
	OAuthAppTypeWeb:      "web",
	OAuthAppTypeMP:       "mp",
	OAuthAppTypeNative:   "native",
	OAuthAppTypeMiniApp:  "miniapp",
	OAuthAppTypeMiniGame: "minigame",
}

var oauthAppTypeLabels = map[int]string{
	OAuthAppTypeWeb:      "PC网站扫码",
	OAuthAppTypeMP:       "公众号H5网页",
	OAuthAppTypeNative:   "原生移动App",
	OAuthAppTypeMiniApp:  "小程序",
	OAuthAppTypeMiniGame: "小游戏",
}

// IsValidOAuthProvider 校验第三方平台整数枚举是否合法。
func IsValidOAuthProvider(provider int) bool {
	_, ok := oauthProviderCodes[provider]
	return ok
}

// OAuthProviderCode 返回第三方平台枚举对应的英文语义码，未知值返回空串。
func OAuthProviderCode(provider int) string {
	return oauthProviderCodes[provider]
}

// OAuthProviderLabel 返回第三方平台枚举对应的中文名称，未知值返回未知平台。
func OAuthProviderLabel(provider int) string {
	if label, ok := oauthProviderLabels[provider]; ok {
		return label
	}
	return "未知平台"
}

// ParseOAuthProviderCode 将外部英文语义码（wechat/qq/douyin/kuaishou）解析为整数枚举。
func ParseOAuthProviderCode(code string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "wechat":
		return OAuthProviderWeChat, true
	case "qq":
		return OAuthProviderQQ, true
	case "douyin":
		return OAuthProviderDouyin, true
	case "kuaishou":
		return OAuthProviderKuaishou, true
	default:
		return 0, false
	}
}

// IsValidOAuthAppType 校验第三方应用终端形态枚举是否合法（1~5）。
func IsValidOAuthAppType(appType int) bool {
	_, ok := oauthAppTypeCodes[appType]
	return ok
}

// OAuthAppTypeCode 返回应用终端形态枚举对应的英文语义码，未知值返回空串。
func OAuthAppTypeCode(appType int) string {
	return oauthAppTypeCodes[appType]
}

// OAuthAppTypeLabel 返回应用终端形态枚举对应的中文名称，未知值返回未知形态。
func OAuthAppTypeLabel(appType int) string {
	if label, ok := oauthAppTypeLabels[appType]; ok {
		return label
	}
	return "未知形态"
}

// ParseOAuthAppTypeCode 将外部英文终端形态码（web/mp/native/miniapp/minigame）解析为整数枚举。
func ParseOAuthAppTypeCode(code string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "web":
		return OAuthAppTypeWeb, true
	case "mp":
		return OAuthAppTypeMP, true
	case "native":
		return OAuthAppTypeNative, true
	case "miniapp":
		return OAuthAppTypeMiniApp, true
	case "minigame":
		return OAuthAppTypeMiniGame, true
	default:
		return 0, false
	}
}

// IsSupportedOAuthAppType 判断指定平台与应用形态组合是否已在当前 SDK 中实现对接。
func IsSupportedOAuthAppType(provider, appType int) bool {
	switch provider {
	case OAuthProviderWeChat:
		return appType == OAuthAppTypeWeb || appType == OAuthAppTypeMP || appType == OAuthAppTypeMiniApp
	case OAuthProviderQQ, OAuthProviderDouyin, OAuthProviderKuaishou:
		return appType == OAuthAppTypeWeb
	default:
		return false
	}
}

// IsValidOAuthStatus 校验第三方主体或应用账号的启停状态是否合法（0 或 1）。
func IsValidOAuthStatus(status int) bool {
	return status == OAuthStatusDisabled || status == OAuthStatusEnabled
}

// IsValidWeChatMPScope 校验微信公众号 H5 授权模式是否为合法值（snsapi_userinfo 或 snsapi_base）。
func IsValidWeChatMPScope(scope string) bool {
	return scope == OAuthWeChatMPScopeUserInfo || scope == OAuthWeChatMPScopeBase
}

// OAuthRegisterWay 根据第三方平台与终端形态返回新用户自动建号时应记录的注册来源枚举。
func OAuthRegisterWay(provider, appType int) int {
	switch provider {
	case OAuthProviderWeChat:
		switch appType {
		case OAuthAppTypeMiniApp, OAuthAppTypeMiniGame:
			return UserRegisterWayWeChatMini
		case OAuthAppTypeMP:
			return UserRegisterWayWeChatMP
		default:
			return UserRegisterWayWeChat
		}
	case OAuthProviderQQ:
		return UserRegisterWayQQ
	case OAuthProviderDouyin:
		return UserRegisterWayDouyin
	case OAuthProviderKuaishou:
		return UserRegisterWayKuaishou
	default:
		return UserRegisterWayUnknown
	}
}
