package model

import (
	"regexp"
	"strings"
)

const (
	// PaymentAccountStatusDisabled 表示支付账号已停用。
	PaymentAccountStatusDisabled = 0
	// PaymentAccountStatusEnabled 表示支付账号启用中。
	PaymentAccountStatusEnabled = 1

	// PaymentSignModePublicKey 表示普通公钥验签模式（应用私钥 + 平台公钥）。
	PaymentSignModePublicKey = 1
	// PaymentSignModeCert 表示公钥证书验签模式（应用私钥 + 应用公钥证书 + 平台公钥证书 + 根证书）。
	PaymentSignModeCert = 2

	// PayTradeTypePage 表示支付宝 PC 电脑网页跳转支付。
	PayTradeTypePage = "page"
	// PayTradeTypeWap 表示支付宝手机浏览器 H5 跳转支付。
	PayTradeTypeWap = "wap"
	// PayTradeTypeApp 表示原生 App SDK 拉起支付（返回 orderStr）。
	PayTradeTypeApp = "app"
	// PayTradeTypeQR 表示当面付 / Native 扫码支付（返回 qrCode）。
	PayTradeTypeQR = "qr"
	// PayTradeTypeH5 表示微信外手机浏览器 H5 支付（预留）。
	PayTradeTypeH5 = "h5"
	// PayTradeTypeJSAPI 表示微信内置浏览器公众号 JSAPI 支付（预留）。
	PayTradeTypeJSAPI = "jsapi"
	// PayTradeTypeMiniApp 表示小程序支付（预留）。
	PayTradeTypeMiniApp = "miniapp"
	// PayTradeTypeFree 表示 0 元 / 优惠券全额抵扣免付。
	PayTradeTypeFree = "free"
)

var paymentAccountCodePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{2,64}$`)

// PaymentAccountWechatAppIDs 预留微信支付同一商户号下按端场景映射的多个 AppID。
type PaymentAccountWechatAppIDs struct {
	MP      string `json:"mp,omitempty"`
	MiniApp string `json:"miniapp,omitempty"`
	App     string `json:"app,omitempty"`
	Web     string `json:"web,omitempty"`
}

// PaymentAccountConfig 描述主库 payment_accounts.config JSONB 中保存的密文凭证与扩展配置。
type PaymentAccountConfig struct {
	PrivateKeyEnc       string                     `json:"private_key_enc,omitempty"`
	AlipayPublicKeyEnc  string                     `json:"alipay_public_key_enc,omitempty"`
	AppCertEnc          string                     `json:"app_cert_enc,omitempty"`
	AlipayPublicCertEnc string                     `json:"alipay_public_cert_enc,omitempty"`
	AlipayRootCertEnc   string                     `json:"alipay_root_cert_enc,omitempty"`
	WechatAPIV3KeyEnc   string                     `json:"wechat_api_v3_key_enc,omitempty"`
	WechatSerialNo      string                     `json:"wechat_serial_no,omitempty"`
	WechatPlatformCert  string                     `json:"wechat_platform_cert_enc,omitempty"`
	WechatAppIDs        PaymentAccountWechatAppIDs `json:"wechat_app_ids,omitempty"`
	NotifyURLOverride   string                     `json:"notify_url_override,omitempty"`
}

// IsValidPaymentProvider 校验支付账号池支持的第三方渠道枚举（2=微信支付，3=支付宝）。
func IsValidPaymentProvider(provider int) bool {
	return provider == PayChannelWechat || provider == PayChannelAlipay
}

// IsValidPaymentSignMode 校验支付验签模式（1=普通公钥，2=公钥证书）。
func IsValidPaymentSignMode(mode int) bool {
	return mode == PaymentSignModePublicKey || mode == PaymentSignModeCert
}

// IsValidPaymentAccountStatus 校验支付账号启停状态（0=停用，1=启用）。
func IsValidPaymentAccountStatus(status int) bool {
	return status == PaymentAccountStatusDisabled || status == PaymentAccountStatusEnabled
}

// IsValidPaymentAccountCode 校验支付账号唯一编码格式（2~64 位字母数字下划线或短横线）。
func IsValidPaymentAccountCode(code string) bool {
	return paymentAccountCodePattern.MatchString(strings.TrimSpace(code))
}

// IsValidAlipayTradeType 校验支付宝支持的 4 种端形态（page / wap / app / qr）。
func IsValidAlipayTradeType(tradeType string) bool {
	switch strings.ToLower(strings.TrimSpace(tradeType)) {
	case PayTradeTypePage, PayTradeTypeWap, PayTradeTypeApp, PayTradeTypeQR:
		return true
	default:
		return false
	}
}

// PaymentSignModeLabel 返回验签模式对应的中文展示名。
func PaymentSignModeLabel(mode int) string {
	switch mode {
	case PaymentSignModePublicKey:
		return "普通公钥模式"
	case PaymentSignModeCert:
		return "公钥证书模式"
	default:
		return "未知模式"
	}
}
