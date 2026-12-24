package model

import (
	"time"

	sharedmodel "project.com/model"
)

const (
	// UserStatusDisabled 表示产品 C 端用户已停用。
	UserStatusDisabled = sharedmodel.UserStatusDisabled
	// UserStatusEnabled 表示产品 C 端用户处于正常启用状态。
	UserStatusEnabled = sharedmodel.UserStatusEnabled
	// UserStatusCancelled 表示产品 C 端用户已注销。
	UserStatusCancelled = sharedmodel.UserStatusCancelled
)

// UserRegisterInput 表示用户注册的领域输入参数（仅支持账号密码与可选昵称）。
type UserRegisterInput struct {
	Username string
	Password string
	Nickname string
}

// User 表示单个产品子库中的公开用户领域模型（手机号与邮箱对外脱敏展示，不含密码哈希）。
type User struct {
	ID        int
	Username  string
	Nickname  string
	Avatar    string
	Phone     *string
	Email     *string
	Status    int
	CreatedAt time.Time
}

// UserProfileUpdateInput 表示已登录用户本人或内部子系统修改昵称与头像的输入参数。
type UserProfileUpdateInput struct {
	Nickname     *string
	Avatar       *string
	IP           string
	OperatorType int
	ClientID     string
}

// UserPasswordChangeInput 表示已登录用户校验旧密码后自助改密的输入参数。
type UserPasswordChangeInput struct {
	OldPassword string
	NewPassword string
	SessionID   string
	IP          string
}

// UserCancelInput 表示已登录用户校验当前密码后自助注销的输入参数。
type UserCancelInput struct {
	Password string
	Reason   string
	IP       string
}
