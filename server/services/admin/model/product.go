package model

import (
	"time"

	sharedmodel "project.com/model"
)

const (
	// ProductStatusDisabled 表示产品已停用（0）。
	ProductStatusDisabled = sharedmodel.ProductStatusDisabled
	// ProductStatusPending 表示产品待建库（1）。
	ProductStatusPending = sharedmodel.ProductStatusPending
	// ProductStatusProvisioning 表示产品建库中（2）。
	ProductStatusProvisioning = sharedmodel.ProductStatusProvisioning
	// ProductStatusReady 表示产品已就绪（3）。
	ProductStatusReady = sharedmodel.ProductStatusReady
	// ProductStatusFailed 表示产品建库失败（4）。
	ProductStatusFailed = sharedmodel.ProductStatusFailed
)

// IsValidProductStatus 校验产品查询状态是否合法（0~4）。
func IsValidProductStatus(status int) bool {
	return sharedmodel.IsValidProductStatus(status)
}

// IsValidProductUpdateStatus 校验产品手工更新状态是否合法（仅允许 0=停用 或 3=已就绪）。
func IsValidProductUpdateStatus(status int) bool {
	return sharedmodel.IsValidProductUpdateStatus(status)
}

// Product 表示管理端视角的产品元数据与分库建库状态。
type Product struct {
	ID                int
	ProductKey        string
	Name              string
	Description       string
	DBName            string
	DBSource          string
	QueueMode         string
	Status            int
	SchemaVersion     string
	ProvisionAttempts int
	LastError         string
	LastRequestedAt   *time.Time
	LastMigratedAt    *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// ProductOption 表示管理端顶部切换器下拉框使用的精简产品选项。
type ProductOption struct {
	ID         int
	ProductKey string
	Name       string
}

// ProductCreateInput 表示创建产品的领域输入参数。
type ProductCreateInput struct {
	ProductKey  string
	Name        string
	Description string
}

// ProductUpdateInput 表示更新产品基础信息与启停状态的领域输入参数。
type ProductUpdateInput struct {
	Name        string
	Description string
	Status      int
}
