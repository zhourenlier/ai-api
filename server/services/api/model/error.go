// Package model 定义用户端服务各层共享的传输无关领域值对象与错误类型。
package model

import "errors"

// ErrorKind 表示用户端领域错误分类，由传输层统一映射为标准 HTTP 状态码。
type ErrorKind string

const (
	ErrorInvalid      ErrorKind = "invalid"
	ErrorUnauthorized ErrorKind = "unauthorized"
	ErrorForbidden    ErrorKind = "forbidden"
	ErrorNotFound     ErrorKind = "not_found"
	ErrorConflict     ErrorKind = "conflict"
	ErrorRateLimited  ErrorKind = "rate_limited"
	ErrorInternal     ErrorKind = "internal"
	ErrorUnavailable  ErrorKind = "unavailable"
)

// Error 表示携带稳定业务响应码、面向调用方提示语及可选退避秒数的领域错误。
type Error struct {
	Kind              ErrorKind
	Code              string
	Message           string
	RetryAfterSeconds int
	Cause             error
}

// Error 返回面向外部调用方的安全错误提示，不泄露底层实现细节。
func (e *Error) Error() string { return e.Message }

// Unwrap 保留底层原因供服务端日志诊断。
func (e *Error) Unwrap() error { return e.Cause }

// NewError 创建不带底层原因的领域错误。
func NewError(kind ErrorKind, code, message string) error {
	return &Error{Kind: kind, Code: code, Message: message}
}

// NewRateLimitError 创建携带 Retry-After 退避秒数的限流或配额超限领域错误。
func NewRateLimitError(code, message string, retryAfterSeconds int) error {
	if retryAfterSeconds < 1 {
		retryAfterSeconds = 1
	}
	return &Error{Kind: ErrorRateLimited, Code: code, Message: message, RetryAfterSeconds: retryAfterSeconds}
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
