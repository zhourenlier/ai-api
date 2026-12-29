package model

import (
	"time"

	sharedmodel "project.com/model"
)

// AdminPaymentAccount 描述管理后台展示的脱敏全局支付账号视图（绝不回显明文私钥与证书）。
type AdminPaymentAccount struct {
	ID                     int                                    `json:"id"`
	Provider               int                                    `json:"provider"`
	Code                   string                                 `json:"code"`
	Name                   string                                 `json:"name"`
	MchID                  string                                 `json:"mchId"`
	AppID                  string                                 `json:"appId"`
	SignMode               int                                    `json:"signMode"`
	IsSandbox              bool                                   `json:"isSandbox"`
	Status                 int                                    `json:"status"`
	Remark                 string                                 `json:"remark"`
	HasPrivateKey          bool                                   `json:"hasPrivateKey"`
	HasAlipayPublicKey     bool                                   `json:"hasAlipayPublicKey"`
	HasAppCert             bool                                   `json:"hasAppCert"`
	HasAlipayPublicCert    bool                                   `json:"hasAlipayPublicCert"`
	HasAlipayRootCert      bool                                   `json:"hasAlipayRootCert"`
	HasWechatAPIV3Key      bool                                   `json:"hasWechatApiV3Key"`
	WechatSerialNo         string                                 `json:"wechatSerialNo"`
	WechatPublicKeyID      string                                 `json:"wechatPublicKeyId"`
	HasWechatPublicKey     bool                                   `json:"hasWechatPublicKey"`
	HasWechatPlatformCert  bool                                   `json:"hasWechatPlatformCert"`
	HasWechatMPSecret      bool                                   `json:"hasWechatMpSecret"`
	HasWechatMiniAppSecret bool                                   `json:"hasWechatMiniAppSecret"`
	WechatAppIDs           sharedmodel.PaymentAccountWechatAppIDs `json:"wechatAppIds"`
	NotifyURLOverride      string                                 `json:"notifyUrlOverride"`
	RenderedNotifyURL      string                                 `json:"renderedNotifyUrl"`
	CreatedAt              time.Time                              `json:"createdAt"`
	UpdatedAt              time.Time                              `json:"updatedAt"`
}

// AdminPaymentAccountOption 描述供产品支付渠道设置与套餐表单下拉选择的轻量支付账号选项。
type AdminPaymentAccountOption struct {
	ID        int    `json:"id"`
	Provider  int    `json:"provider"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	AppID     string `json:"appId"`
	MchID     string `json:"mchId"`
	IsSandbox bool   `json:"isSandbox"`
}

// AdminPaymentAccountSaveInput 描述新增或更新全局支付账号的业务入参（密钥留空表示更新时保留原密文）。
type AdminPaymentAccountSaveInput struct {
	Provider            int
	Code                string
	Name                string
	MchID               string
	AppID               string
	SignMode            int
	IsSandbox           bool
	Status              int
	Remark              string
	PrivateKey          string
	AlipayPublicKey     string
	AppCert             string
	AlipayPublicCert    string
	AlipayRootCert      string
	WechatAPIV3Key      string
	WechatSerialNo      string
	WechatPublicKeyID   string
	WechatPublicKey     string
	WechatPlatformCert  string
	WechatMPSecret      string
	WechatMiniAppSecret string
	WechatAppIDs        sharedmodel.PaymentAccountWechatAppIDs
	NotifyURLOverride   string
}

// AdminPaymentAccountListFilter 描述管理后台分页查询支付账号池的过滤条件。
type AdminPaymentAccountListFilter struct {
	Provider *int
	Status   *int
	Keyword  string
}

// AdminProductPaymentChannelsView 描述管理后台查看/保存单个产品支付渠道配置时返回的视图（含渲染后的回调与收银台预览）。
type AdminProductPaymentChannelsView struct {
	Setting              sharedmodel.PaymentChannelsSetting `json:"setting"`
	RenderedCheckoutURL  string                             `json:"renderedCheckoutUrl"`
	RenderedAlipayNotify string                             `json:"renderedAlipayNotifyUrl"`
	RenderedWechatNotify string                             `json:"renderedWechatNotifyUrl"`
}

// AdminPaymentAccountRecord 描述仓储层向业务层返回的脱离开 Ent 的主库支付账号领域记录。
type AdminPaymentAccountRecord struct {
	ID        int
	Provider  int
	Code      string
	Name      string
	MchID     string
	AppID     string
	SignMode  int
	IsSandbox bool
	Config    sharedmodel.PaymentAccountConfig
	Status    int
	Remark    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// AdminPaymentAccountWrite 描述业务层向仓储层写入加密后支付账号的纯领域入参。
type AdminPaymentAccountWrite struct {
	Provider  int
	Code      string
	Name      string
	MchID     string
	AppID     string
	SignMode  int
	IsSandbox bool
	Config    sharedmodel.PaymentAccountConfig
	Status    int
	Remark    string
}
