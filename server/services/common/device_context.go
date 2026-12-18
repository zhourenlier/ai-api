package common

import (
	"context"
	"net/http"
	"strings"
	"unicode"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/pkg/messaging"
)

const (
	// DeviceCodeHeader 是客户端所有业务请求必传的设备唯一标识 HTTP Header 名称。
	DeviceCodeHeader = "X-Device-Code"
	// DeviceOsHeader 是客户端所有业务请求携带的操作系统平台 HTTP Header 名称。
	DeviceOsHeader = "X-Device-Os"
	// DeviceCodeContextKey 是在 Gin 上下文中保存最终生效设备码的键名。
	DeviceCodeContextKey = "device_code"
	// DeviceOsContextKey 是在 Gin 上下文中保存客户端操作系统平台枚举的键名。
	DeviceOsContextKey = "device_os"
	// maxDeviceCodeLength 限制设备码最大长度，对齐数据库 varchar(120)。
	maxDeviceCodeLength = 120
)

type deviceCodeCtxKey struct{}
type deviceOsCtxKey struct{}

// DeviceResolverMiddleware 负责确定最终生效的客户端设备码与操作系统平台（已登录时优先采用 UserPrincipal 中的 deviceCode）。
type DeviceResolverMiddleware struct{}

// NewDeviceResolverMiddleware 创建全局客户端设备上下文解析中间件。
func NewDeviceResolverMiddleware() *DeviceResolverMiddleware {
	return &DeviceResolverMiddleware{}
}

// Handler 返回标准 Gin 中间件：校验设备码必填且合法，并无阻塞解析 X-Device-Os 写入上下文。
func (m *DeviceResolverMiddleware) Handler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		deviceCode := strings.TrimSpace(ctx.GetHeader(DeviceCodeHeader))
		if principal, ok := GetUserPrincipal(ctx); ok && principal.DeviceCode != "" {
			deviceCode = principal.DeviceCode
		}
		if deviceCode == "" {
			httpx.Failure(ctx, http.StatusBadRequest, "DEVICE_CODE_REQUIRED", "请求头缺少设备标识 X-Device-Code")
			ctx.Abort()
			return
		}
		if !IsValidDeviceCode(deviceCode) {
			httpx.Failure(ctx, http.StatusBadRequest, "DEVICE_CODE_INVALID", "设备标识 X-Device-Code 格式不合法或超过 120 字符")
			ctx.Abort()
			return
		}
		deviceOs := messaging.ParseDeviceOs(ctx.GetHeader(DeviceOsHeader))
		ctx.Set(DeviceCodeContextKey, deviceCode)
		ctx.Set(DeviceOsContextKey, deviceOs)
		reqCtx := WithDeviceCode(ctx.Request.Context(), deviceCode)
		reqCtx = WithDeviceOs(reqCtx, deviceOs)
		ctx.Request = ctx.Request.WithContext(reqCtx)
		ctx.Next()
	}
}

// IsValidDeviceCode 校验设备码长度在 1~120 之间且不包含控制字符。
func IsValidDeviceCode(code string) bool {
	if code == "" || len(code) > maxDeviceCodeLength {
		return false
	}
	for _, r := range code {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// WithDeviceCode 将最终生效的设备码写入标准 context.Context，供下游业务层统一读取。
func WithDeviceCode(ctx context.Context, deviceCode string) context.Context {
	return context.WithValue(ctx, deviceCodeCtxKey{}, deviceCode)
}

// DeviceCodeFromContext 从标准 context.Context 提取经中间件校验并可能由登录 Token 覆盖的设备码。
func DeviceCodeFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	code, _ := ctx.Value(deviceCodeCtxKey{}).(string)
	return code
}

// WithDeviceOs 将解析后的客户端操作系统平台枚举写入标准 context.Context。
func WithDeviceOs(ctx context.Context, deviceOs int) context.Context {
	return context.WithValue(ctx, deviceOsCtxKey{}, messaging.NormalizeDeviceOs(deviceOs))
}

// DeviceOsFromContext 从标准 context.Context 提取客户端操作系统平台枚举（默认 0=unknown）。
func DeviceOsFromContext(ctx context.Context) int {
	if ctx == nil {
		return messaging.DeviceOsUnknown
	}
	osCode, ok := ctx.Value(deviceOsCtxKey{}).(int)
	if !ok {
		return messaging.DeviceOsUnknown
	}
	return messaging.NormalizeDeviceOs(osCode)
}

// GetDeviceCode 从 Gin 上下文中提取最终生效的客户端设备码。
func GetDeviceCode(ctx *gin.Context) string {
	if ctx == nil {
		return ""
	}
	if val, ok := ctx.Get(DeviceCodeContextKey); ok {
		if code, valid := val.(string); valid {
			return code
		}
	}
	return DeviceCodeFromContext(ctx.Request.Context())
}

// GetDeviceOs 从 Gin 上下文中提取解析后的客户端操作系统平台枚举。
func GetDeviceOs(ctx *gin.Context) int {
	if ctx == nil {
		return messaging.DeviceOsUnknown
	}
	if val, ok := ctx.Get(DeviceOsContextKey); ok {
		if osCode, valid := val.(int); valid {
			return messaging.NormalizeDeviceOs(osCode)
		}
	}
	return DeviceOsFromContext(ctx.Request.Context())
}
