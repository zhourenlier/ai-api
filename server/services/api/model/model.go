// Package model 定义用户端服务各层共享的传输无关领域值对象与错误类型。
package model

import (
	"errors"
	"time"

	sharedmodel "project.com/model"
)

const (
	// UserStatusDisabled 表示产品 C 端用户已停用。
	UserStatusDisabled = sharedmodel.UserStatusDisabled
	// UserStatusEnabled 表示产品 C 端用户处于正常启用状态。
	UserStatusEnabled = sharedmodel.UserStatusEnabled

	// SourceEventVisit 表示落地页访问事件（1）。
	SourceEventVisit = sharedmodel.SourceEventVisit
	// SourceEventDownload 表示安装包下载事件（2）。
	SourceEventDownload = sharedmodel.SourceEventDownload
	// SourceEventPreinstall 表示安装包启动事件（3）。
	SourceEventPreinstall = sharedmodel.SourceEventPreinstall
	// SourceEventInstall 表示安装成功事件（4）。
	SourceEventInstall = sharedmodel.SourceEventInstall
	// SourceEventInstallFail 表示安装失败事件（5）。
	SourceEventInstallFail = sharedmodel.SourceEventInstallFail
	// SourceEventOnline 表示客户端上线活跃事件（6）。
	SourceEventOnline = sharedmodel.SourceEventOnline
	// SourceEventLogin 表示用户登录事件（7）。
	SourceEventLogin = sharedmodel.SourceEventLogin
	// SourceEventOrder 表示创建订单事件（8）。
	SourceEventOrder = sharedmodel.SourceEventOrder
	// SourceEventBuy 表示购买支付成功事件（9）。
	SourceEventBuy = sharedmodel.SourceEventBuy
	// SourceEventUninstall 表示卸载事件（10）。
	SourceEventUninstall = sharedmodel.SourceEventUninstall

	// DeviceOsUnknown 表示未知平台（0）。
	DeviceOsUnknown = sharedmodel.DeviceOsUnknown
	// DeviceOsAndroid 表示 Android 平台（1）。
	DeviceOsAndroid = sharedmodel.DeviceOsAndroid
	// DeviceOsIOS 表示 iOS 平台（2）。
	DeviceOsIOS = sharedmodel.DeviceOsIOS
	// DeviceOsHarmony 表示 HarmonyOS 平台（3）。
	DeviceOsHarmony = sharedmodel.DeviceOsHarmony
	// DeviceOsWindows 表示 Windows 平台（4）。
	DeviceOsWindows = sharedmodel.DeviceOsWindows
	// DeviceOsMacOS 表示 macOS 平台（5）。
	DeviceOsMacOS = sharedmodel.DeviceOsMacOS
	// DeviceOsWeb 表示 Web 平台（6）。
	DeviceOsWeb = sharedmodel.DeviceOsWeb
)

// IsValidSourceEventType 校验整数事件类型是否合法（1~10）。
func IsValidSourceEventType(eventType int) bool {
	return sharedmodel.IsValidSourceEventType(eventType)
}

// SourceEventTypeName 返回整数事件类型对应的英文语义名。
func SourceEventTypeName(eventType int) string {
	return sharedmodel.SourceEventTypeName(eventType)
}

// NormalizeDeviceOs 将非法设备平台枚举值归一为 DeviceOsUnknown（0）。
func NormalizeDeviceOs(osCode int) int {
	return sharedmodel.NormalizeDeviceOs(osCode)
}

// ErrorKind 表示用户端领域错误分类，由传输层统一映射为标准 HTTP 状态码。
type ErrorKind string

const (
	ErrorInvalid      ErrorKind = "invalid"
	ErrorUnauthorized ErrorKind = "unauthorized"
	ErrorForbidden    ErrorKind = "forbidden"
	ErrorNotFound     ErrorKind = "not_found"
	ErrorConflict     ErrorKind = "conflict"
	ErrorInternal     ErrorKind = "internal"
	ErrorUnavailable  ErrorKind = "unavailable"
)

// Error 表示携带稳定业务响应码与面向调用方提示语的领域错误。
type Error struct {
	Kind    ErrorKind
	Code    string
	Message string
	Cause   error
}

// Error 返回面向外部调用方的安全错误提示，不泄露底层实现细节。
func (e *Error) Error() string { return e.Message }

// Unwrap 保留底层原因供服务端日志诊断。
func (e *Error) Unwrap() error { return e.Cause }

// NewError 创建不带底层原因的领域错误。
func NewError(kind ErrorKind, code, message string) error {
	return &Error{Kind: kind, Code: code, Message: message}
}

// WrapError 将底层持久化或基础设施错误封装为稳定领域错误。
func WrapError(kind ErrorKind, code, message string, cause error) error {
	return &Error{Kind: kind, Code: code, Message: message, Cause: cause}
}

// AsError 提取领域错误供 HTTP 层映射状态码与响应码。
func AsError(err error) (*Error, bool) {
	var target *Error
	return target, errors.As(err, &target)
}

// ProductTarget 描述请求上下文中已解析的目标产品信息，内部一律使用整数 ID 路由连接池。
type ProductTarget struct {
	ID        int
	Key       string
	QueueMode string
}

// UserRegisterInput 表示用户注册的领域输入参数。
type UserRegisterInput struct {
	Username string
	Password string
	Nickname string
	Phone    *string
}

// User 表示单个产品子库中的公开用户领域模型（不含密码哈希与手机号等私密字段）。
type User struct {
	ID        int
	Username  string
	Nickname  string
	Status    int
	CreatedAt time.Time
}

// UserLoginInput 表示客户端用户登录的领域入参。
type UserLoginInput struct {
	Username   string
	Password   string
	DeviceCode string
}

// UserAuthRecord 表示仅用于服务端密码校验的内部用户认证记录。
type UserAuthRecord struct {
	User         User
	PasswordHash string
}

// UserLoginResult 表示客户端用户登录成功后的令牌与公开资料结果。
type UserLoginResult struct {
	Token string
	User  User
}

// SourceEventReportInput 表示客户端上报单条推广渠道闭环事件的领域入参。
type SourceEventReportInput struct {
	Source     string
	EventType  int
	DeviceCode string
	Os         int
}

// SourceEventReportResult 表示事件受理入队后的响应结果。
type SourceEventReportResult struct {
	MessageID  string
	EventType  int
	DeviceCode string
	Accepted   bool
}
