package model

const (
	// MaintenanceStatusDisabled 表示单产品维护通知已关闭。
	MaintenanceStatusDisabled = 0
	// MaintenanceStatusEnabled 表示单产品维护通知已开启（用户端返回 503）。
	MaintenanceStatusEnabled = 1
)

var maintenanceStatusNames = map[int]string{
	MaintenanceStatusDisabled: "disabled",
	MaintenanceStatusEnabled:  "enabled",
}

var maintenanceStatusLabels = map[int]string{
	MaintenanceStatusDisabled: "已关闭",
	MaintenanceStatusEnabled:  "维护开启中",
}

// IsValidMaintenanceStatus 校验维护通知状态是否合法（0=关闭 或 1=开启）。
func IsValidMaintenanceStatus(status int) bool {
	return status == MaintenanceStatusDisabled || status == MaintenanceStatusEnabled
}

// MaintenanceStatusName 返回维护通知状态对应的英文语义名，未知值返回 unknown。
func MaintenanceStatusName(status int) string {
	if name, ok := maintenanceStatusNames[status]; ok {
		return name
	}
	return "unknown"
}

// MaintenanceStatusLabel 返回维护通知状态对应的中文说明，未知值返回未知状态。
func MaintenanceStatusLabel(status int) string {
	if label, ok := maintenanceStatusLabels[status]; ok {
		return label
	}
	return "未知状态"
}
