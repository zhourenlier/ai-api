// Package model 定义与传输层和持久化实现解耦的管理端领域值对象与错误类型。
package model

import "errors"

// ErrorKind 表示管理端领域错误分类，由传输层统一映射为标准 HTTP 状态码。
type ErrorKind string

const (
	ErrorInvalid         ErrorKind = "invalid"
	ErrorUnauthenticated ErrorKind = "unauthenticated"
	ErrorForbidden       ErrorKind = "forbidden"
	ErrorNotFound        ErrorKind = "not_found"
	ErrorConflict        ErrorKind = "conflict"
	ErrorRateLimited     ErrorKind = "rate_limited"
	ErrorInternal        ErrorKind = "internal"
	ErrorUnavailable     ErrorKind = "unavailable"
)

// Error 表示携带稳定业务响应码、面向调用方安全提示语及可选退避秒数的领域错误。
type Error struct {
	Kind              ErrorKind
	Code, Message     string
	RetryAfterSeconds int
	Cause             error
}

// Error 返回不泄露内部原因的领域错误消息。
func (e *Error) Error() string { return e.Message }

// Unwrap 保留底层错误供服务端诊断，HTTP 响应不得直接输出该错误。
func (e *Error) Unwrap() error { return e.Cause }

// NewError 创建不携带 HTTP 状态的领域错误。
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

// WrapError 将底层错误封装为稳定领域错误。
func WrapError(kind ErrorKind, code, message string, cause error) error {
	return &Error{Kind: kind, Code: code, Message: message, Cause: cause}
}

// AsError 提取领域错误以供传输层映射。
func AsError(err error) (*Error, bool) {
	var target *Error
	return target, errors.As(err, &target)
}
