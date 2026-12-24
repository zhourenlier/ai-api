package model

const (
	// SettingKeyAuth 标识产品子库 settings 表中保存用户认证与注册开关的配置键。
	SettingKeyAuth = "auth"

	// DefaultAuthMaxDevices 表示单用户在单个产品下默认允许同时在线的最大设备数。
	DefaultAuthMaxDevices = 3
	// MinAuthMaxDevices 表示单用户允许配置的最小同时在线设备数。
	MinAuthMaxDevices = 1
	// MaxAuthMaxDevices 表示单用户允许配置的最大同时在线设备数。
	MaxAuthMaxDevices = 10
)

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
