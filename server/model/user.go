package model

const (
	// UserStatusDisabled 表示产品 C 端用户账号已停用。
	UserStatusDisabled = 0
	// UserStatusEnabled 表示产品 C 端用户账号处于正常启用状态。
	UserStatusEnabled = 1
)

var userStatusNames = map[int]string{
	UserStatusDisabled: "disabled",
	UserStatusEnabled:  "enabled",
}

var userStatusLabels = map[int]string{
	UserStatusDisabled: "已停用",
	UserStatusEnabled:  "正常",
}

// IsValidUserStatus 校验产品用户状态是否合法（0=停用 或 1=正常）。
func IsValidUserStatus(status int) bool {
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
