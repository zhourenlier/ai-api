package model

const (
	// ProductSchemaVersion 标识产品子库公共表结构的唯一当前版本号（与 Atlas 最新迁移版本对齐），供建库、迁移与消息事件共用。
	ProductSchemaVersion = "20261225000003"

	// ProductQueueModeShared 表示产品走共用队列（product.shared.<key>.*）。
	ProductQueueModeShared = "shared"
	// ProductQueueModeDedicated 表示产品走独享队列（product.dedicated.<key>.*）。
	ProductQueueModeDedicated = "dedicated"

	// ProductStatusDisabled 表示产品已停用（拒绝业务访问与新连接）。
	ProductStatusDisabled = 0
	// ProductStatusPending 表示产品已登记，等待异步建库与迁移。
	ProductStatusPending = 1
	// ProductStatusProvisioning 表示 Worker 正在为产品执行受控建库与表结构迁移。
	ProductStatusProvisioning = 2
	// ProductStatusReady 表示产品库已就绪，可正常承接业务请求。
	ProductStatusReady = 3
	// ProductStatusFailed 表示最近一次建库或迁移失败，需排查后重触发。
	ProductStatusFailed = 4
)

var productStatusNames = map[int]string{
	ProductStatusDisabled:     "disabled",
	ProductStatusPending:      "pending",
	ProductStatusProvisioning: "provisioning",
	ProductStatusReady:        "ready",
	ProductStatusFailed:       "failed",
}

var productStatusLabels = map[int]string{
	ProductStatusDisabled:     "已停用",
	ProductStatusPending:      "待建库",
	ProductStatusProvisioning: "建库中",
	ProductStatusReady:        "已就绪",
	ProductStatusFailed:       "建库失败",
}

// IsValidProductStatus 校验产品生命周期状态是否处于合法范围（0~4）。
func IsValidProductStatus(status int) bool {
	_, ok := productStatusNames[status]
	return ok
}

// IsValidProductUpdateStatus 校验管理端手工修改产品状态是否合法（仅允许 0=停用 或 3=已就绪）。
func IsValidProductUpdateStatus(status int) bool {
	return status == ProductStatusDisabled || status == ProductStatusReady
}

// ProductStatusName 返回产品状态对应的英文语义名，未知值返回 unknown。
func ProductStatusName(status int) string {
	if name, ok := productStatusNames[status]; ok {
		return name
	}
	return "unknown"
}

// ProductStatusLabel 返回产品状态对应的中文说明，未知值返回未知状态。
func ProductStatusLabel(status int) string {
	if label, ok := productStatusLabels[status]; ok {
		return label
	}
	return "未知状态"
}
