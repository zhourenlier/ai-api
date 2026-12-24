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
	// ProductUserStatusCancelled 表示产品 C 端用户已注销（2）。
	ProductUserStatusCancelled = sharedmodel.UserStatusCancelled
)

// IsValidProductUserStatus 校验产品用户状态筛选值是否合法（0=停用、1=正常、2=已注销）。
func IsValidProductUserStatus(status int) bool {
	return sharedmodel.IsValidUserStatus(status)
}

// IsValidProductUserManageStatus 校验管理端编辑允许设置的用户状态（仅 0=停用 或 1=正常）。
func IsValidProductUserManageStatus(status int) bool {
	return sharedmodel.IsValidUserManageStatus(status)
}

// ProductUser 表示产品子库中的 C 端用户领域模型（不含密码哈希）。
type ProductUser struct {
	ID          int
	Username    string
	Nickname    string
	Avatar      string
	Phone       *string
	Email       *string
	RegisterWay int
	Remark      *string
	LastLoginAt *time.Time
	Status      int
	CancelledAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ProductUserListFilter 表示管理端查询产品用户列表的过滤条件。
type ProductUserListFilter struct {
	ID       *int
	Username string
	Phone    string
	Email    string
	Status   *int
}

// ProductUserActor 描述发起后台产品用户写操作的管理员信息与来源 IP。
type ProductUserActor struct {
	AdminID int
	IP      string
}

// ProductUserCreateInput 表示管理端创建产品用户的输入参数。
type ProductUserCreateInput struct {
	Username string
	Password string
	Nickname string
	Avatar   string
	Phone    *string
	Email    *string
	Remark   *string
	Status   int
}

// ProductUserUpdateInput 表示管理端修改产品用户资料与状态的输入参数。
type ProductUserUpdateInput struct {
	Nickname  string
	Avatar    *string
	Phone     *string
	SetPhone  bool
	Email     *string
	SetEmail  bool
	Remark    *string
	SetRemark bool
	Status    int
}

// ProductUserOperationLog 表示产品子库中的单条用户操作或注销备份日志。
type ProductUserOperationLog struct {
	ID           int
	UserID       int
	Type         int
	OperatorType int
	OperatorID   int
	OperatorName string
	Params       map[string]any
	IP           *string
	CreatedAt    time.Time
}

// ProductUserOperationLogPage 表示游标分页形式的用户操作日志查询结果。
type ProductUserOperationLogPage struct {
	Items      []ProductUserOperationLog
	NextCursor int
	HasMore    bool
}

// ProductUserSession 表示产品子库中的单条用户登录会话与在线设备状态。
type ProductUserSession struct {
	ID               string
	UserID           int
	DeviceCode       string
	Os               int
	IP               *string
	UserAgent        string
	LoginWay         int
	TokenGen         int
	Active           bool
	RefreshExpiresAt time.Time
	LastRefreshedAt  *time.Time
	CreatedAt        time.Time
	RevokedAt        *time.Time
	RevokeReason     *int
}
