package model

const (
	// UserOperatorTypeUser 表示由 C 端用户本人发起的操作。
	UserOperatorTypeUser = 1
	// UserOperatorTypeAdmin 表示由平台管理员在后台发起的操作。
	UserOperatorTypeAdmin = 2
	// UserOperatorTypeInternal 表示由内部子系统经 sysKey 令牌代发起的操作。
	UserOperatorTypeInternal = 3

	// UserOpUpdateNickname 表示用户本人修改昵称。
	UserOpUpdateNickname = 1
	// UserOpUpdateAvatar 表示用户本人修改头像。
	UserOpUpdateAvatar = 2
	// UserOpChangePassword 表示用户本人修改密码。
	UserOpChangePassword = 3
	// UserOpBindPhone 表示用户本人绑定或换绑手机号（预留）。
	UserOpBindPhone = 4
	// UserOpBindEmail 表示用户本人绑定或换绑邮箱（预留）。
	UserOpBindEmail = 5
	// UserOpSelfCancel 表示用户本人注销账号。
	UserOpSelfCancel = 6
	// UserOpUpdateProfile 表示用户本人同时修改多项公开资料（昵称/头像）。
	UserOpUpdateProfile = 7
	// UserOpBindOAuth 表示用户本人绑定第三方平台账号。
	UserOpBindOAuth = 8
	// UserOpUnbindOAuth 表示用户本人解绑第三方平台账号。
	UserOpUnbindOAuth = 9

	// UserOpAdminCreate 表示管理员在后台创建用户。
	UserOpAdminCreate = 11
	// UserOpAdminUpdate 表示管理员在后台修改用户资料。
	UserOpAdminUpdate = 12
	// UserOpAdminResetPassword 表示管理员在后台重置用户密码。
	UserOpAdminResetPassword = 13
	// UserOpAdminToggleStatus 表示管理员在后台启停用户账号。
	UserOpAdminToggleStatus = 14
	// UserOpAdminCancel 表示管理员在后台注销用户账号。
	UserOpAdminCancel = 15
	// UserOpAdminKickSession 表示管理员在后台强制下线用户设备会话。
	UserOpAdminKickSession = 16
)

var userOperationLabels = map[int]string{
	UserOpUpdateNickname:     "修改昵称",
	UserOpUpdateAvatar:       "修改头像",
	UserOpChangePassword:     "修改密码",
	UserOpBindPhone:          "绑定/换绑手机",
	UserOpBindEmail:          "绑定/换绑邮箱",
	UserOpSelfCancel:         "用户注销",
	UserOpUpdateProfile:      "修改个人资料",
	UserOpBindOAuth:          "绑定第三方账号",
	UserOpUnbindOAuth:        "解绑第三方账号",
	UserOpAdminCreate:        "后台创建用户",
	UserOpAdminUpdate:        "后台修改资料",
	UserOpAdminResetPassword: "后台重置密码",
	UserOpAdminToggleStatus:  "后台启停账号",
	UserOpAdminCancel:        "后台注销用户",
	UserOpAdminKickSession:   "后台强制下线",
}

// UserOperationLabel 返回用户操作类型对应的中文说明，未知值返回未知操作。
func UserOperationLabel(opType int) string {
	if label, ok := userOperationLabels[opType]; ok {
		return label
	}
	return "未知操作"
}

// UserOperatorTypeLabel 返回操作发起方类型对应的中文说明。
func UserOperatorTypeLabel(operatorType int) string {
	switch operatorType {
	case UserOperatorTypeUser:
		return "用户本人"
	case UserOperatorTypeAdmin:
		return "管理员"
	case UserOperatorTypeInternal:
		return "内部系统"
	default:
		return "未知"
	}
}
