package v1

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/api/model"
)

// WriteError 将用户端领域错误分类映射为标准 HTTP 状态码与统一响应信封。
func WriteError(ctx *gin.Context, err error) {
	writeError(ctx, err)
}

// writeError 将用户端领域错误分类映射为标准 HTTP 状态码与统一响应信封。
func writeError(ctx *gin.Context, err error) {
	typed, ok := model.AsError(err)
	if !ok {
		httpx.Failure(ctx, http.StatusInternalServerError, "INTERNAL_ERROR", "服务暂时不可用")
		return
	}
	if typed.Kind == model.ErrorRateLimited {
		httpx.TooManyRequests(ctx, typed.Code, typed.Message, typed.RetryAfterSeconds)
		return
	}
	status := map[model.ErrorKind]int{
		model.ErrorInvalid:      http.StatusBadRequest,
		model.ErrorUnauthorized: http.StatusUnauthorized,
		model.ErrorForbidden:    http.StatusForbidden,
		model.ErrorNotFound:     http.StatusNotFound,
		model.ErrorConflict:     http.StatusConflict,
		model.ErrorRateLimited:  http.StatusTooManyRequests,
		model.ErrorInternal:     http.StatusInternalServerError,
		model.ErrorUnavailable:  http.StatusServiceUnavailable,
	}[typed.Kind]
	if status == 0 {
		status = http.StatusInternalServerError
	}
	httpx.Failure(ctx, status, typed.Code, typed.Message)
}
