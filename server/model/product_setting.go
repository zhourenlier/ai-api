package model

import (
	"net/url"
	"strings"
)

const (
	// SettingKeyAuth 标识产品子库 settings 表中保存用户认证与注册开关的配置键。
	SettingKeyAuth = "auth"
	// SettingKeyPaymentCallback 标识产品子库 settings 表中保存全局统一支付/退款异步回调地址与签名密钥的配置键。
	SettingKeyPaymentCallback = "payment_callback"

	// DefaultAuthMaxDevices 表示单用户在单个产品下默认允许同时在线的最大设备数。
	DefaultAuthMaxDevices = 3
	// MinAuthMaxDevices 表示单用户允许配置的最小同时在线设备数。
	MinAuthMaxDevices = 1
	// MaxAuthMaxDevices 表示单用户允许配置的最大同时在线设备数。
	MaxAuthMaxDevices = 10
)

// PaymentCallbackSetting 描述产品级全局统一的支付成功与退款成功异步 HTTP 回调配置。
type PaymentCallbackSetting struct {
	Enabled    bool   `json:"enabled"`
	NotifyURL  string `json:"notify_url"`
	SignSecret string `json:"sign_secret"`
}

// DefaultPaymentCallbackSetting 返回未配置时的默认关闭态全局回调配置。
func DefaultPaymentCallbackSetting() PaymentCallbackSetting {
	return PaymentCallbackSetting{
		Enabled:    false,
		NotifyURL:  "",
		SignSecret: "",
	}
}

// NormalizePaymentCallbackSetting 清洗全局支付/退款回调配置的首尾空白字符。
func NormalizePaymentCallbackSetting(setting PaymentCallbackSetting) PaymentCallbackSetting {
	setting.NotifyURL = strings.TrimSpace(setting.NotifyURL)
	setting.SignSecret = strings.TrimSpace(setting.SignSecret)
	return setting
}

// MaskSignSecret 将回调签名密钥脱敏为掩码字符串供管理后台回显，绝不向前端下发明文密钥。
func MaskSignSecret(secret string) string {
	trimmed := strings.TrimSpace(secret)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) <= 4 {
		return "****"
	}
	return trimmed[:2] + "****" + trimmed[len(trimmed)-2:]
}

// IsMaskedSignSecret 判断后台提交的密钥字段是否为原掩码占位值（用于判断管理员是否未修改密钥）。
func IsMaskedSignSecret(secret string) bool {
	return strings.Contains(strings.TrimSpace(secret), "****")
}

// ValidatePaymentCallbackSetting 校验全局支付/退款回调配置合法性，返回空字符串表示通过。
func ValidatePaymentCallbackSetting(setting PaymentCallbackSetting) string {
	setting = NormalizePaymentCallbackSetting(setting)
	if len(setting.NotifyURL) > 500 {
		return "全局回调地址长度不能超过 500 个字符"
	}
	if len(setting.SignSecret) > 128 {
		return "回调签名密钥长度不能超过 128 个字符"
	}
	if setting.Enabled && setting.NotifyURL == "" {
		return "开启全局支付/退款回调时必须填写回调地址"
	}
	if setting.NotifyURL != "" {
		parsed, err := url.Parse(setting.NotifyURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return "回调地址必须为合法的 http 或 https URL"
		}
	}
	return ""
}

// AuthSetting 描述单个产品子库中的用户注册、登录开关及同时在线设备上限配置。
type AuthSetting struct {
	PasswordRegisterEnabled bool `json:"password_register_enabled"`
	PasswordLoginEnabled    bool `json:"password_login_enabled"`
	MaxDevices              int  `json:"max_devices"`
}

// DefaultAuthSetting 返回未配置时的默认产品认证设置（默认开启账号密码注册与登录、最多 3 台设备）。
func DefaultAuthSetting() AuthSetting {
	return AuthSetting{
		PasswordRegisterEnabled: true,
		PasswordLoginEnabled:    true,
		MaxDevices:              DefaultAuthMaxDevices,
	}
}

// NormalizeAuthSetting 将读取到的认证设置做兜底规整，确保设备上限落在安全范围内。
func NormalizeAuthSetting(setting AuthSetting) AuthSetting {
	if setting.MaxDevices < MinAuthMaxDevices {
		setting.MaxDevices = DefaultAuthMaxDevices
	}
	if setting.MaxDevices > MaxAuthMaxDevices {
		setting.MaxDevices = MaxAuthMaxDevices
	}
	return setting
}

// ValidateAuthSetting 校验后台提交的产品认证设置是否合法，返回空字符串表示通过。
func ValidateAuthSetting(setting AuthSetting) string {
	if setting.MaxDevices < MinAuthMaxDevices || setting.MaxDevices > MaxAuthMaxDevices {
		return "同时在线设备上限必须在 1~10 之间"
	}
	return ""
}
