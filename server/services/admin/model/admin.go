package model

import (
	"time"

	sharedmodel "project.com/model"
)

const (
	// StatusDisabled 表示管理员账号已停用（0）。
	StatusDisabled = sharedmodel.AdminStatusDisabled
	// StatusEnabled 表示管理员账号处于启用状态（1）。
	StatusEnabled = sharedmodel.AdminStatusEnabled
	// StatusDeleted 表示管理员账号已软删除（2，仅展示态）。
	StatusDeleted = sharedmodel.AdminStatusDeleted
)

// IsValidAdminStatus 校验管理员可写状态是否合法（0=停用 或 1=启用）。
func IsValidAdminStatus(status int) bool {
	return sharedmodel.IsValidAdminStatus(status)
}

// AdminInput 表示创建或更新管理员账号的领域入参。
type AdminInput struct {
	Username, DisplayName, Password, PasswordHash string
	Status                                        int
	GroupIDs                                      []int
}

// Admin 表示管理端管理员账号领域模型。
type Admin struct {
	ID                                  int
	Username, DisplayName, PasswordHash string
	Status                              int
	IsRoot                              bool
	TokenVersion                        int
	TOTPSecretEnc                       string
	TOTPEnabled                         bool
	PasswordChangedAt                   *time.Time
	Locked                              bool
	DeletedAt                           *time.Time
	CreatedAt                           time.Time
	Groups                              []Group
}

// GroupInput 表示创建或更新权限组的领域入参。
type GroupInput struct {
	Name, Description string
	PermissionCodes   []string
	AllProducts       *bool
	ProductIDs        []int
}

// Group 表示管理端权限组领域模型。
type Group struct {
	ID                int
	Name, Description string
	IsRoot            bool
	AllProducts       bool
	ProductIDs        []int
	PermissionCodes   []string
	AdminCount        int
	CreatedAt         time.Time
}

// Permission 表示系统权限项领域模型。
type Permission struct {
	ID                 int
	Code, Name, Module string
}

// PermissionInput 表示同步权限目录时的单条权限入参。
type PermissionInput struct{ Code, Name, Module string }
