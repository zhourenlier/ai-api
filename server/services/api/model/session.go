package model

import "time"

// UserLoginInput 表示客户端用户登录的领域入参（含设备上下文与来源信息）。
type UserLoginInput struct {
	Username   string
	Password   string
	DeviceCode string
	Os         int
	IP         string
	UserAgent  string
}

// UserAuthRecord 表示仅用于服务端密码校验的内部用户认证记录。
type UserAuthRecord struct {
	User         User
	PasswordHash string
}

// UserTokenPair 表示登录或刷新后签发的双 Token 凭证及其过期时间。
type UserTokenPair struct {
	AccessToken      string
	AccessExpiresAt  time.Time
	RefreshToken     string
	RefreshExpiresAt time.Time
}

// UserLoginResult 表示客户端用户登录成功后的双令牌与公开资料结果。
type UserLoginResult struct {
	Tokens UserTokenPair
	User   User
}

// UserRefreshInput 表示客户端提交双 Token 主动刷新所需的参数。
type UserRefreshInput struct {
	RefreshToken string
	DeviceCode   string
}

// CreateSessionInput 描述登录事务中创建会话与执行设备上限挤下线的领域入参。
type CreateSessionInput struct {
	SessionID        string
	UserID           int
	DeviceCode       string
	Os               int
	IP               string
	UserAgent        string
	LoginWay         int
	RefreshHash      string
	RefreshExpiresAt time.Time
	MaxDevices       int
}

// RefreshSessionInput 描述双 Token 主动刷新事务的领域入参。
type RefreshSessionInput struct {
	SessionID      string
	DeviceCode     string
	PresentedHash  string
	NewRefreshHash string
	RefreshTTL     time.Duration
	RefreshGrace   time.Duration
	SessionMaxLife time.Duration
	Now            time.Time
}

// RefreshSessionResult 描述刷新事务成功后的最新会话代号与滑动过期时间。
type RefreshSessionResult struct {
	UserID           int
	Gen              int
	RefreshExpiresAt time.Time
}
