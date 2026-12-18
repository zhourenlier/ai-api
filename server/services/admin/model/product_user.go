package model

import (
	"time"

	sharedmodel "project.com/model"
)

const (
	// ProductUserStatusDisabled 表示产品 C 端用户已停用（0）。
	ProductUserStatusDisabled = sharedmodel.UserStatusDisabled
	// ProductUserStatusEnabled 表示产品 C 端用户处于正常状态（1）。
	ProductUserStatusEnabled = sharedmodel.UserStatusEnabled
)

// IsValidProductUserStatus 校验产品用户状态是否合法（0=停用 或 1=正常）。
func IsValidProductUserStatus(status int) bool {
	return sharedmodel.IsValidUserStatus(status)
}

// ProductUser 表示产品子库中的 C 端用户领域模型。
type ProductUser struct {
	ID        int
	Username  string
	Nickname  string
	Phone     *string
	Status    int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ProductUserUpdateInput 表示管理端修改产品用户昵称与状态的输入参数。
type ProductUserUpdateInput struct {
	Nickname string
	Status   int
}
