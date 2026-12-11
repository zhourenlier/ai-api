// Package model defines persistence- and transport-neutral admin domain values.
package model

import (
	"errors"
	"time"
)

const (
	StatusEnabled       = "enabled"
	StatusDisabled      = "disabled"
	PrincipalContextKey = "admin_principal"
)

type ErrorKind string

const (
	ErrorInvalid         ErrorKind = "invalid"
	ErrorUnauthenticated ErrorKind = "unauthenticated"
	ErrorForbidden       ErrorKind = "forbidden"
	ErrorNotFound        ErrorKind = "not_found"
	ErrorConflict        ErrorKind = "conflict"
	ErrorInternal        ErrorKind = "internal"
)

type Error struct {
	Kind          ErrorKind
	Code, Message string
	Cause         error
}

// Error 返回不泄露内部原因的领域错误消息。
func (e *Error) Error() string { return e.Message }

// Unwrap 保留底层错误供服务端诊断，HTTP 响应不得直接输出该错误。
func (e *Error) Unwrap() error { return e.Cause }

// NewError 创建不携带 HTTP 状态的领域错误。
func NewError(kind ErrorKind, code, message string) error {
	return &Error{Kind: kind, Code: code, Message: message}
}

// WrapError 将底层错误封装为稳定领域错误。
func WrapError(kind ErrorKind, code, message string, cause error) error {
	return &Error{Kind: kind, Code: code, Message: message, Cause: cause}
}

// AsError 提取领域错误以供传输层映射。
func AsError(err error) (*Error, bool) {
	var target *Error
	return target, errors.As(err, &target)
}

type Page struct{ Page, PageSize int }

// Offset 计算分页偏移量。
func (p Page) Offset() int { return (p.Page - 1) * p.PageSize }

// Normalize 限制页码和每页数量。
func (p Page) Normalize() Page {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PageSize < 1 {
		p.PageSize = 20
	}
	if p.PageSize > 100 {
		p.PageSize = 100
	}
	return p
}

type RequestMeta struct{ RequestID, IP, UserAgent string }

type Principal struct {
	AdminID                          int
	Username, DisplayName, SessionID string
	Permissions                      map[string]struct{}
}

// Has 判断主体是否拥有指定权限。
func (p Principal) Has(permission string) bool {
	_, ok := p.Permissions[permission]
	return ok
}

type AdminInput struct {
	Username, DisplayName, Password, PasswordHash, Status string
	GroupIDs                                              []int
}

type Admin struct {
	ID                                  int
	Username, DisplayName, PasswordHash string
	Status                              string
	IsRoot                              bool
	TokenVersion                        int
	DeletedAt                           *time.Time
	CreatedAt                           time.Time
	Groups                              []Group
}

type GroupInput struct {
	Name, Description string
	PermissionCodes   []string
}

type Group struct {
	ID                int
	Name, Description string
	IsRoot            bool
	PermissionCodes   []string
	AdminCount        int
	CreatedAt         time.Time
}

type Permission struct {
	ID                 int
	Code, Name, Module string
}

type PermissionInput struct{ Code, Name, Module string }

type LoginLogInput struct {
	AdminID                                                   *int
	Username, Event, Result, Reason, RequestID, IP, UserAgent string
}

type LoginLog struct {
	ID        int
	AdminID   *int
	Username  string
	Event     string
	Result    string
	Reason    string
	RequestID string
	IP        string
	UserAgent string
	CreatedAt time.Time
}

type OperationLogInput struct {
	AdminID                                                                                                                 *int
	ActorUsername, PermissionCode, Action, TargetType, TargetID, RequestID, IP, UserAgent, Result, ErrorCode, ChangeSummary string
	DurationMS                                                                                                              int64
}

type OperationLog struct {
	ID             int
	AdminID        *int
	ActorUsername  string
	PermissionCode string
	Action         string
	TargetType     string
	TargetID       string
	RequestID      string
	IP             string
	UserAgent      string
	Result         string
	ErrorCode      string
	DurationMS     int64
	ChangeSummary  string
	CreatedAt      time.Time
}
