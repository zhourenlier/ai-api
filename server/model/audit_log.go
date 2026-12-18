package model

const (
	// AuditResultSuccess 表示管理员操作或登录审计结果为成功。
	AuditResultSuccess = "success"
	// AuditResultFailure 表示管理员操作或登录审计结果为失败。
	AuditResultFailure = "failure"

	// LoginEventLogin 表示管理员登录审计事件。
	LoginEventLogin = "login"
	// LoginEventLogout 表示管理员登出审计事件。
	LoginEventLogout = "logout"
)
