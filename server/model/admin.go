// Package model 作为全仓共享的零依赖实体状态与枚举常量真相源，按业务表分文件维护整数编码与映射函数。
package model

const (
	// AdminStatusDisabled 表示管理员账号已停用。
	AdminStatusDisabled = 0
	// AdminStatusEnabled 表示管理员账号处于正常启用状态。
	AdminStatusEnabled = 1
	// AdminStatusDeleted 表示管理员账号已软删除（仅用于展示态）。
	AdminStatusDeleted = 2
)

var adminStatusNames = map[int]string{
	AdminStatusDisabled: "disabled",
	AdminStatusEnabled:  "enabled",
	AdminStatusDeleted:  "deleted",
}

var adminStatusLabels = map[int]string{
	AdminStatusDisabled: "已停用",
	AdminStatusEnabled:  "启用中",
	AdminStatusDeleted:  "已删除",
}

// IsValidAdminStatus 校验管理员可写状态是否合法（仅允许 0=停用 或 1=启用）。
func IsValidAdminStatus(status int) bool {
	return status == AdminStatusDisabled || status == AdminStatusEnabled
}

// AdminStatusName 返回管理员状态对应的英文语义名，未知值返回 unknown。
func AdminStatusName(status int) string {
	if name, ok := adminStatusNames[status]; ok {
		return name
	}
	return "unknown"
}

// AdminStatusLabel 返回管理员状态对应的中文说明，未知值返回未知状态。
func AdminStatusLabel(status int) string {
	if label, ok := adminStatusLabels[status]; ok {
		return label
	}
	return "未知状态"
}
