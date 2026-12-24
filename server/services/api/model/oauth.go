package model

import (
	"time"

	sharedmodel "project.com/model"
)

// ProductOAuthConfigItem 描述从主库解析并缓存的单个产品已启用第三方应用配置。
type ProductOAuthConfigItem struct {
	OAuthAppID int                        `json:"oauthAppId"`
	Provider   int                        `json:"provider"`
	AppType    int                        `json:"appType"`
	SubjectID  int                        `json:"subjectId"`
	AppID      string                     `json:"appId"`
	Config     sharedmodel.OAuthAppConfig `json:"config"`
	IsDefault  bool                       `json:"isDefault"`
}

// OAuthAuthorizeInput 描述发起网页扫码或微信公众号 H5 授权跳转的领域输入。
type OAuthAuthorizeInput struct {
	Provider   string
	AppType    string
	AppID      string
	Scope      string
	DeviceCode string
}

// OAuthAuthorizeResult 描述签发一次性 state 后返回的第三方授权跳转地址。
type OAuthAuthorizeResult struct {
	Provider      string `json:"provider"`
	AppType       string `json:"appType"`
	AuthorizeURL  string `json:"authorizeUrl"`
	State         string `json:"state"`
	ExpireSeconds int    `json:"expireSeconds"`
}

// OAuthCallbackInput 描述第三方网页扫码或公众号 H5 授权回调的领域输入。
type OAuthCallbackInput struct {
	Code       string
	State      string
	DeviceCode string
	Os         int
	IP         string
	UserAgent  string
}

// OAuthMiniAppLoginInput 描述微信小程序等端内 code 直登或绑定的领域输入。
type OAuthMiniAppLoginInput struct {
	Provider   string
	Code       string
	AppID      string
	DeviceCode string
	Os         int
	IP         string
	UserAgent  string
}

// OAuthResolveUserInput 描述按第三方身份寻址或自动建号所需的输入参数。
type OAuthResolveUserInput struct {
	Provider   int
	AppType    int
	SubjectID  int
	OAuthAppID int
	AppID      string
	OpenID     string
	UnionID    string
	Nickname   string
}

// OAuthBindInput 描述已登录用户在个人中心绑定第三方身份所需的输入参数。
type OAuthBindInput struct {
	Provider   int
	AppType    int
	SubjectID  int
	OAuthAppID int
	AppID      string
	OpenID     string
	UnionID    string
	Nickname   string
	IP         string
}

// UserOAuthBindingSummary 描述个人中心按平台聚合展示的第三方绑定状态（不对外暴露第三方昵称与头像）。
type UserOAuthBindingSummary struct {
	Provider      int       `json:"provider"`
	ProviderCode  string    `json:"providerCode"`
	ProviderLabel string    `json:"providerLabel"`
	AppTypes      []string  `json:"appTypes"`
	BoundAt       time.Time `json:"boundAt"`
}
