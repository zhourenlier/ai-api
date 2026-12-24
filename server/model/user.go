package model

import "fmt"

const (
	// UserStatusDisabled 表示产品 C 端用户账号已停用。
	UserStatusDisabled = 0
	// UserStatusEnabled 表示产品 C 端用户账号处于正常启用状态。
	UserStatusEnabled = 1
	// UserStatusCancelled 表示产品 C 端用户账号已注销（清空唯一值并不可恢复）。
	UserStatusCancelled = 2

	// UserRegisterWayUnknown 表示历史存量或未标记注册方式的用户。
	UserRegisterWayUnknown = 0
	// UserRegisterWayPassword 表示通过用户端账号密码接口注册。
	UserRegisterWayPassword = 1
	// UserRegisterWayAdmin 表示由管理后台创建。
	UserRegisterWayAdmin = 2
	// UserRegisterWayPhone 预留：手机号注册。
	UserRegisterWayPhone = 3
	// UserRegisterWayWeChat 预留：微信注册。
	UserRegisterWayWeChat = 4
	// UserRegisterWayEmail 预留：邮箱注册。
	UserRegisterWayEmail = 5
	// UserRegisterWayQQ 表示 QQ 注册。
	UserRegisterWayQQ = 6
	// UserRegisterWayDouyin 表示抖音注册。
	UserRegisterWayDouyin = 7
	// UserRegisterWayKuaishou 表示快手注册。
	UserRegisterWayKuaishou = 8
	// UserRegisterWayWeChatMini 表示微信小程序/小游戏注册。
	UserRegisterWayWeChatMini = 9
	// UserRegisterWayWeChatMP 表示微信公众号 H5 网页授权注册。
	UserRegisterWayWeChatMP = 10
	// UserRegisterWayGuest 预留：游客/设备试玩注册。
	UserRegisterWayGuest = 11
)

var userStatusNames = map[int]string{
	UserStatusDisabled:  "disabled",
	UserStatusEnabled:   "enabled",
	UserStatusCancelled: "cancelled",
}

var userStatusLabels = map[int]string{
	UserStatusDisabled:  "已停用",
	UserStatusEnabled:   "正常",
	UserStatusCancelled: "已注销",
}

var userRegisterWayLabels = map[int]string{
	UserRegisterWayUnknown:    "未知",
	UserRegisterWayPassword:   "账号密码",
	UserRegisterWayAdmin:      "后台创建",
	UserRegisterWayPhone:      "手机号",
	UserRegisterWayWeChat:     "微信",
	UserRegisterWayEmail:      "邮箱",
	UserRegisterWayQQ:         "QQ",
	UserRegisterWayDouyin:     "抖音",
	UserRegisterWayKuaishou:   "快手",
	UserRegisterWayWeChatMini: "微信小程序",
	UserRegisterWayWeChatMP:   "微信公众号H5",
	UserRegisterWayGuest:      "游客",
}

// IsValidUserStatus 校验产品用户状态是否合法（0=停用、1=正常、2=已注销）。
func IsValidUserStatus(status int) bool {
	_, ok := userStatusNames[status]
	return ok
}

// IsValidUserManageStatus 校验后台启停编辑允许设置的用户状态（仅允许 0=停用 或 1=正常）。
func IsValidUserManageStatus(status int) bool {
	return status == UserStatusDisabled || status == UserStatusEnabled
}

// UserStatusName 返回产品用户状态对应的英文语义名，未知值返回 unknown。
func UserStatusName(status int) string {
	if name, ok := userStatusNames[status]; ok {
		return name
	}
	return "unknown"
}

// UserStatusLabel 返回产品用户状态对应的中文说明，未知值返回未知状态。
func UserStatusLabel(status int) string {
	if label, ok := userStatusLabels[status]; ok {
		return label
	}
	return "未知状态"
}

// UserRegisterWayLabel 返回用户注册方式对应的中文说明，未知值返回未知。
func UserRegisterWayLabel(way int) string {
	if label, ok := userRegisterWayLabels[way]; ok {
		return label
	}
	return "未知"
}

// CancelledUsername 生成注销后的占位用户名（~c<id>），因包含 ~ 字符绝不会与合法注册用户名冲突。
func CancelledUsername(userID int) string {
	return fmt.Sprintf("~c%d", userID)
}
