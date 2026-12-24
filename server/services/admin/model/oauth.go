package model

import "time"

// OAuthSubjectItem 描述管理端展示的第三方开放平台开发者主体信息。
type OAuthSubjectItem struct {
	ID            int       `json:"id"`
	Provider      int       `json:"provider"`
	ProviderCode  string    `json:"providerCode"`
	ProviderLabel string    `json:"providerLabel"`
	Name          string    `json:"name"`
	Status        int       `json:"status"`
	Remark        string    `json:"remark"`
	AppCount      int       `json:"appCount"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// OAuthSubjectFilter 描述管理端按平台、状态与关键字过滤主体列表的条件。
type OAuthSubjectFilter struct {
	Provider *int
	Status   *int
	Keyword  string
}

// OAuthAppFilter 描述管理端按平台、形态、主体与状态过滤应用账号池的条件。
type OAuthAppFilter struct {
	Provider  *int
	AppType   *int
	SubjectID *int
	Status    *int
	Keyword   string
}

// CreateOAuthSubjectInput 描述管理端新增开放平台主体的请求参数。
type CreateOAuthSubjectInput struct {
	Provider int
	Name     string
	Status   *int
	Remark   string
}

// UpdateOAuthSubjectInput 描述管理端编辑开放平台主体的请求参数。
type UpdateOAuthSubjectInput struct {
	Name   *string
	Status *int
	Remark *string
}

// OAuthAppConfigView 描述对外展示的脱敏应用配置（绝不包含明文或密文密钥）。
type OAuthAppConfigView struct {
	SecretMasked   string   `json:"secretMasked"`
	RedirectURI    string   `json:"redirectUri,omitempty"`
	Scopes         []string `json:"scopes,omitempty"`
	MPAuthScope    string   `json:"mpAuthScope,omitempty"`
	UnionIDEnabled *bool    `json:"unionIdEnabled,omitempty"`
}

// OAuthAppConfigInput 描述管理端提交的应用配置参数。
type OAuthAppConfigInput struct {
	AppSecret      string   `json:"appSecret"`
	RedirectURI    *string  `json:"redirectUri"`
	Scopes         []string `json:"scopes"`
	MPAuthScope    *string  `json:"mpAuthScope"`
	UnionIDEnabled *bool    `json:"unionIdEnabled"`
}

// OAuthAppItem 描述管理端展示的全局第三方应用账号信息。
type OAuthAppItem struct {
	ID            int                `json:"id"`
	Provider      int                `json:"provider"`
	ProviderCode  string             `json:"providerCode"`
	ProviderLabel string             `json:"providerLabel"`
	AppType       int                `json:"appType"`
	AppTypeCode   string             `json:"appTypeCode"`
	AppTypeLabel  string             `json:"appTypeLabel"`
	SubjectID     *int               `json:"subjectId"`
	SubjectName   string             `json:"subjectName"`
	Name          string             `json:"name"`
	AppID         string             `json:"appId"`
	Config        OAuthAppConfigView `json:"config"`
	Status        int                `json:"status"`
	Remark        string             `json:"remark"`
	ProductCount  int                `json:"productCount"`
	CreatedAt     time.Time          `json:"createdAt"`
	UpdatedAt     time.Time          `json:"updatedAt"`
}

// CreateOAuthAppInput 描述管理端新增第三方应用账号的参数。
type CreateOAuthAppInput struct {
	Provider  int
	AppType   int
	SubjectID *int
	Name      string
	AppID     string
	Config    OAuthAppConfigInput
	Status    *int
	Remark    string
}

// UpdateOAuthAppInput 描述管理端编辑第三方应用账号的参数。
type UpdateOAuthAppInput struct {
	SubjectID    *int
	ClearSubject bool
	Name         *string
	AppID        *string
	Config       *OAuthAppConfigInput
	Status       *int
	Remark       *string
}

// OAuthAppOptions 描述产品设置下拉选择所需的启用主体与应用列表。
type OAuthAppOptions struct {
	Subjects []OAuthSubjectItem `json:"subjects"`
	Apps     []OAuthAppItem     `json:"apps"`
}

// ProductOAuthAppItem 描述产品当前选用的单条第三方应用映射明细。
type ProductOAuthAppItem struct {
	ID            int    `json:"id"`
	ProductID     int    `json:"productId"`
	Provider      int    `json:"provider"`
	ProviderCode  string `json:"providerCode"`
	ProviderLabel string `json:"providerLabel"`
	AppType       int    `json:"appType"`
	AppTypeCode   string `json:"appTypeCode"`
	AppTypeLabel  string `json:"appTypeLabel"`
	OAuthAppID    int    `json:"oauthAppId"`
	IsDefault     bool   `json:"isDefault"`
	Enabled       bool   `json:"enabled"`
	SubjectID     *int   `json:"subjectId"`
	SubjectName   string `json:"subjectName"`
	AppName       string `json:"appName"`
	AppID         string `json:"appId"`
}

// ProductOAuthSetting 描述单个产品的完整第三方登录应用选用配置。
type ProductOAuthSetting struct {
	ProductID int                   `json:"productId"`
	Items     []ProductOAuthAppItem `json:"items"`
}

// ProductOAuthAppBindingInput 描述保存产品第三方登录配置时的单项输入。
type ProductOAuthAppBindingInput struct {
	OAuthAppID int   `json:"oauthAppId"`
	IsDefault  *bool `json:"isDefault"`
	Enabled    *bool `json:"enabled"`
}
