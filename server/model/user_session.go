package model

const (
	// SessionRevokeReasonKicked 表示因超出最大设备上限被新登录挤下线。
	SessionRevokeReasonKicked = 1
	// SessionRevokeReasonSameDeviceRelogin 表示同一设备重复登录替换旧会话。
	SessionRevokeReasonSameDeviceRelogin = 2
	// SessionRevokeReasonLogout 表示用户主动退出登录。
	SessionRevokeReasonLogout = 3
	// SessionRevokeReasonPasswordChanged 表示用户本人修改密码触发其他设备下线。
	SessionRevokeReasonPasswordChanged = 4
	// SessionRevokeReasonAdminResetPassword 表示管理员重置密码触发全设备下线。
	SessionRevokeReasonAdminResetPassword = 5
	// SessionRevokeReasonAdminDisabled 表示管理员停用账号触发全设备下线。
	SessionRevokeReasonAdminDisabled = 6
	// SessionRevokeReasonCancelled 表示账号注销触发全设备下线。
	SessionRevokeReasonCancelled = 7
	// SessionRevokeReasonAdminKicked 表示管理员在后台强制下线。
	SessionRevokeReasonAdminKicked = 8
	// SessionRevokeReasonRefreshReused 表示检测到过期刷新凭证重放，安全吊销会话。
	SessionRevokeReasonRefreshReused = 9
)

var sessionRevokeReasonLabels = map[int]string{
	SessionRevokeReasonKicked:             "超出设备上限被挤下线",
	SessionRevokeReasonSameDeviceRelogin:  "同设备重新登录",
	SessionRevokeReasonLogout:             "主动退出登录",
	SessionRevokeReasonPasswordChanged:    "修改密码下线",
	SessionRevokeReasonAdminResetPassword: "后台重置密码",
	SessionRevokeReasonAdminDisabled:      "后台停用账号",
	SessionRevokeReasonCancelled:          "账号已注销",
	SessionRevokeReasonAdminKicked:        "后台强制下线",
	SessionRevokeReasonRefreshReused:      "刷新凭证异常重放",
}

// SessionRevokeReasonLabel 返回会话失效原因对应的中文说明。
func SessionRevokeReasonLabel(reason int) string {
	if label, ok := sessionRevokeReasonLabels[reason]; ok {
		return label
	}
	return "未知原因"
}
