// Package httpx 定义统一 HTTP JSON 响应信封、状态码输出与上下文追踪键。
package httpx

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

const (
	// RequestIDKey 是在 Gin 上下文中保存请求追踪 ID 的键名。
	RequestIDKey = "request_id"
	// ResponseCodeKey 是在 Gin 上下文中保存业务响应码的键名。
	ResponseCodeKey = "response_code"
	// ProductIDKey 是在 Gin 上下文中保存当前整数产品 ID 的键名，供流程日志记录使用。
	ProductIDKey = "product_id"
)

// Response 表示全系统统一的 HTTP JSON 响应信封结构。
type Response struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data"`
	RequestID string `json:"requestId"`
}

// Success 输出 HTTP 200 成功响应与统一信封。
func Success(ctx *gin.Context, data any, message string) {
	writeSuccess(ctx, http.StatusOK, data, message)
}

// Created 输出 HTTP 201 创建成功响应与统一信封。
func Created(ctx *gin.Context, data any, message string) {
	writeSuccess(ctx, http.StatusCreated, data, message)
}

// Accepted 输出 HTTP 202 异步受理成功响应与统一信封。
func Accepted(ctx *gin.Context, data any, message string) {
	writeSuccess(ctx, http.StatusAccepted, data, message)
}

// Failure 输出不携带额外数据的错误响应与统一信封。
func Failure(ctx *gin.Context, status int, code, message string) {
	FailureWithData(ctx, status, code, message, nil)
}

// TooManyRequests 输出 HTTP 429 限流或配额超限响应信封，并在 retryAfterSeconds 大于 0 时写入 Retry-After 响应头。
func TooManyRequests(ctx *gin.Context, code, message string, retryAfterSeconds int) {
	if retryAfterSeconds > 0 {
		ctx.Header("Retry-After", strconv.Itoa(retryAfterSeconds))
	}
	Failure(ctx, http.StatusTooManyRequests, code, message)
}

// FailureWithData 输出可携带结构化详情（如维护公告信息）的错误响应与统一信封。
func FailureWithData(ctx *gin.Context, status int, code, message string, data any) {
	ctx.Set(ResponseCodeKey, code)
	requestID, _ := ctx.Get(RequestIDKey)
	requestIDValue, _ := requestID.(string)
	ctx.JSON(status, Response{Code: code, Message: message, Data: data, RequestID: requestIDValue})
}

// writeSuccess 统一写入 OK 业务码与指定 2xx HTTP 状态码。
func writeSuccess(ctx *gin.Context, status int, data any, message string) {
	ctx.Set(ResponseCodeKey, "OK")
	requestID, _ := ctx.Get(RequestIDKey)
	requestIDValue, _ := requestID.(string)
	ctx.JSON(status, Response{Code: "OK", Message: message, Data: data, RequestID: requestIDValue})
}
