package model

import "time"

// LoginLogInput 表示写入管理员登录审计日志的领域入参。
type LoginLogInput struct {
	AdminID                                                   *int
	Username, Event, Result, Reason, RequestID, IP, UserAgent string
}

// LoginLog 表示管理员登录审计日志领域模型。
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

// OperationLogInput 表示写入管理员操作审计日志的领域入参。
type OperationLogInput struct {
	AdminID                                                                                                                 *int
	ActorUsername, PermissionCode, Action, TargetType, TargetID, RequestID, IP, UserAgent, Result, ErrorCode, ChangeSummary string
	DurationMS                                                                                                              int64
}

// OperationLog 表示管理员操作审计日志领域模型。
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
