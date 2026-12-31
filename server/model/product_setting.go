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
	// SettingKeyPaymentChannels 标识产品子库 settings 表中保存产品级支付渠道默认收单账号与收银台模板的配置键。
	SettingKeyPaymentChannels = "payment_channels"
	// SettingKeyPoints 标识产品子库 settings 表中保存活动积分持有上限与刷新有效天数规则的配置键。
	SettingKeyPoints = "points"
	// SettingKeySMS 标识产品子库 settings 表中保存产品级短信签名与场景模板覆盖的配置键。
	SettingKeySMS = "sms"

	// DefaultActivityPointsMaxCenti 表示未配置时默认的活动积分持有上限（1000 积分 = 100000 centi）。
	DefaultActivityPointsMaxCenti int64 = 1000 * PointScale
	// DefaultActivityPointsExpireDays 表示未配置时默认的活动积分刷新有效天数（30 天）。
	DefaultActivityPointsExpireDays = 30
	// MaxActivityPointsExpireDays 表示活动积分单次刷新有效天数的最大允许值（3650 天）。
	MaxActivityPointsExpireDays = 3650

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

// PaymentChannelEntrySetting 描述单个支付渠道（如支付宝或微信）的产品级默认配置。
type PaymentChannelEntrySetting struct {
	Enabled            bool   `json:"enabled"`
	DefaultAccountCode string `json:"default_account_code"`
	NotifyURLTemplate  string `json:"notify_url_template"`
}

// PaymentChannelsSetting 描述产品子库 settings.payment_channels 下的全部收单渠道与收银台 URL 模板配置。
type PaymentChannelsSetting struct {
	CheckoutURLTemplate string                     `json:"checkout_url_template"`
	Alipay              PaymentChannelEntrySetting `json:"alipay"`
	Wechat              PaymentChannelEntrySetting `json:"wechat"`
}

// DefaultPaymentChannelsSetting 返回未配置时的默认产品支付渠道设置（默认关闭，预填标准 common_url 模板）。
func DefaultPaymentChannelsSetting() PaymentChannelsSetting {
	return PaymentChannelsSetting{
		CheckoutURLTemplate: "{common_url}/pay/{product_key}/{order_no}",
		Alipay: PaymentChannelEntrySetting{
			Enabled:            false,
			DefaultAccountCode: "",
			NotifyURLTemplate:  "{common_url}/webhooks/alipay/notify/{account_code}",
		},
		Wechat: PaymentChannelEntrySetting{
			Enabled:            false,
			DefaultAccountCode: "",
			NotifyURLTemplate:  "{common_url}/webhooks/wechat/notify/{account_code}",
		},
	}
}

// NormalizePaymentChannelsSetting 清洗产品支付渠道配置首尾空白，并为缺省模板补充标准默认值。
func NormalizePaymentChannelsSetting(setting PaymentChannelsSetting) PaymentChannelsSetting {
	defaults := DefaultPaymentChannelsSetting()
	setting.CheckoutURLTemplate = strings.TrimSpace(setting.CheckoutURLTemplate)
	if setting.CheckoutURLTemplate == "" {
		setting.CheckoutURLTemplate = defaults.CheckoutURLTemplate
	}
	setting.Alipay.DefaultAccountCode = strings.TrimSpace(setting.Alipay.DefaultAccountCode)
	setting.Alipay.NotifyURLTemplate = strings.TrimSpace(setting.Alipay.NotifyURLTemplate)
	if setting.Alipay.NotifyURLTemplate == "" {
		setting.Alipay.NotifyURLTemplate = defaults.Alipay.NotifyURLTemplate
	}
	setting.Wechat.DefaultAccountCode = strings.TrimSpace(setting.Wechat.DefaultAccountCode)
	setting.Wechat.NotifyURLTemplate = strings.TrimSpace(setting.Wechat.NotifyURLTemplate)
	if setting.Wechat.NotifyURLTemplate == "" {
		setting.Wechat.NotifyURLTemplate = defaults.Wechat.NotifyURLTemplate
	}
	return setting
}

// ValidatePaymentChannelsSetting 校验产品级支付渠道配置字段长度与启用态必填项，返回空字符串表示通过。
func ValidatePaymentChannelsSetting(setting PaymentChannelsSetting) string {
	setting = NormalizePaymentChannelsSetting(setting)
	if len(setting.CheckoutURLTemplate) > 500 {
		return "收银台地址模板长度不能超过 500 个字符"
	}
	if len(setting.Alipay.NotifyURLTemplate) > 500 || len(setting.Wechat.NotifyURLTemplate) > 500 {
		return "异步回调地址模板长度不能超过 500 个字符"
	}
	if setting.Alipay.DefaultAccountCode != "" && !IsValidPaymentAccountCode(setting.Alipay.DefaultAccountCode) {
		return "支付宝默认账号编码格式不合法"
	}
	if setting.Wechat.DefaultAccountCode != "" && !IsValidPaymentAccountCode(setting.Wechat.DefaultAccountCode) {
		return "微信默认账号编码格式不合法"
	}
	return ""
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

// PointsSetting 描述产品级积分规则配置（settings.points），控制活动积分持有上限（支持 2 位小数）与每次增分后的有效天数。
type PointsSetting struct {
	ActivityMaxPoints  PointAmount `json:"activity_max_points"`
	ActivityExpireDays int         `json:"activity_expire_days"`
}

// DefaultPointsSetting 返回未配置时的默认产品积分规则（活动上限 1000 积分、有效天数 30 天）。
func DefaultPointsSetting() PointsSetting {
	return PointsSetting{
		ActivityMaxPoints:  PointAmountFromCenti(DefaultActivityPointsMaxCenti),
		ActivityExpireDays: DefaultActivityPointsExpireDays,
	}
}

// NormalizePointsSetting 对读取到的产品积分规则做安全兜底归一化。
func NormalizePointsSetting(setting PointsSetting) PointsSetting {
	if setting.ActivityMaxPoints < 0 {
		setting.ActivityMaxPoints = 0
	}
	if setting.ActivityExpireDays <= 0 {
		setting.ActivityExpireDays = DefaultActivityPointsExpireDays
	}
	if setting.ActivityExpireDays > MaxActivityPointsExpireDays {
		setting.ActivityExpireDays = MaxActivityPointsExpireDays
	}
	return setting
}

// ValidatePointsSetting 校验后台提交的产品积分规则是否合法，返回空字符串表示通过。
func ValidatePointsSetting(setting PointsSetting) string {
	if setting.ActivityMaxPoints < 0 || setting.ActivityMaxPoints.Centi() > MaxPointCenti {
		return "活动积分上限必须为非负数且不超过安全上限"
	}
	if setting.ActivityExpireDays < 1 || setting.ActivityExpireDays > MaxActivityPointsExpireDays {
		return "活动积分有效天数必须在 1~3650 之间"
	}
	return ""
}

// SMSSceneSetting 描述单个短信业务场景的产品级签名与模板覆盖配置（留空自动回退全局默认）。
type SMSSceneSetting struct {
	TemplateID string `json:"template_id"`
	SignName   string `json:"sign_name"`
}

// SMSScenesSetting 聚合 login 与 bind 两个业务场景的产品级短信模板覆盖。
type SMSScenesSetting struct {
	Login SMSSceneSetting `json:"login"`
	Bind  SMSSceneSetting `json:"bind"`
}

// SMSSetting 描述产品子库 settings.sms 表中保存的产品默认签名与各场景模板覆盖配置。
type SMSSetting struct {
	SignName string           `json:"sign_name"`
	Scenes   SMSScenesSetting `json:"scenes"`
}

// DefaultSMSSetting 返回未配置时的空产品短信覆盖配置（全部留空，回退至全局默认配置）。
func DefaultSMSSetting() SMSSetting {
	return SMSSetting{}
}

// NormalizeSMSSetting 清洗产品短信签名与场景模板覆盖配置的首尾空白字符。
func NormalizeSMSSetting(setting SMSSetting) SMSSetting {
	setting.SignName = strings.TrimSpace(setting.SignName)
	setting.Scenes.Login.TemplateID = strings.TrimSpace(setting.Scenes.Login.TemplateID)
	setting.Scenes.Login.SignName = strings.TrimSpace(setting.Scenes.Login.SignName)
	setting.Scenes.Bind.TemplateID = strings.TrimSpace(setting.Scenes.Bind.TemplateID)
	setting.Scenes.Bind.SignName = strings.TrimSpace(setting.Scenes.Bind.SignName)
	return setting
}

// ValidateSMSSetting 校验管理端提交的产品短信签名与场景模板覆盖长度合法性，空串代表清除覆盖回退全局。
func ValidateSMSSetting(setting SMSSetting) string {
	setting = NormalizeSMSSetting(setting)
	if len([]rune(setting.SignName)) > 64 {
		return "产品默认短信签名长度不能超过 64 个字符"
	}
	if len([]rune(setting.Scenes.Login.SignName)) > 64 || len([]rune(setting.Scenes.Bind.SignName)) > 64 {
		return "场景独立短信签名长度不能超过 64 个字符"
	}
	if len(setting.Scenes.Login.TemplateID) > 64 || len(setting.Scenes.Bind.TemplateID) > 64 {
		return "场景短信模板编码长度不能超过 64 个字符"
	}
	return ""
}
