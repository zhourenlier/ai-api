package model

import (
	"time"

	sharedmodel "project.com/model"
)

const (
	// MaintenanceStatusDisabled 表示维护通知已关闭（0）。
	MaintenanceStatusDisabled = sharedmodel.MaintenanceStatusDisabled
	// MaintenanceStatusEnabled 表示维护通知已开启（1）。
	MaintenanceStatusEnabled = sharedmodel.MaintenanceStatusEnabled
)

// IsValidMaintenanceStatus 校验维护通知状态是否合法（0=关闭 或 1=开启）。
func IsValidMaintenanceStatus(status int) bool {
	return sharedmodel.IsValidMaintenanceStatus(status)
}

// MaintenanceNotice 表示主库中单个产品的维护通知领域模型。
type MaintenanceNotice struct {
	ID        int
	ProductID int
	Title     string
	Content   string
	Status    int
	StartAt   *time.Time
	EndAt     *time.Time
	UpdatedBy *int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// MaintenanceNoticeCreateInput 表示创建单产品维护通知的输入参数。
type MaintenanceNoticeCreateInput struct {
	ProductID int
	Title     string
	Content   string
	Status    int
	StartAt   *time.Time
	EndAt     *time.Time
	UpdatedBy *int
}

// MaintenanceNoticeUpdateInput 表示更新单产品维护通知的输入参数（不可变更所属 ProductID）。
type MaintenanceNoticeUpdateInput struct {
	Title     string
	Content   string
	Status    int
	StartAt   *time.Time
	EndAt     *time.Time
	UpdatedBy *int
}
