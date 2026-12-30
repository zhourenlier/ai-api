package httpmw

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
)

// RequireProductContext 读取经 ResolveProduct 解析的产品上下文；缺失时直接写入 400 错误信封并返回 false。
func RequireProductContext(ctx *gin.Context) (ProductContext, bool) {
	product, ok := GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return ProductContext{}, false
	}
	return product, true
}

// RequireUserPrincipal 读取经用户鉴权中间件写入上下文的有效登录主体；缺失或无用户 ID 时直接写入 401 错误信封并返回 false。
func RequireUserPrincipal(ctx *gin.Context) (UserPrincipal, bool) {
	return RequireUserPrincipalWithMessage(ctx, "请先登录")
}

// RequireUserPrincipalWithMessage 与 RequireUserPrincipal 语义一致，但允许调用方保留各接口既有的 401 提示文案。
func RequireUserPrincipalWithMessage(ctx *gin.Context, message string) (UserPrincipal, bool) {
	principal, ok := GetUserPrincipal(ctx)
	if !ok || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", message)
		return UserPrincipal{}, false
	}
	return principal, true
}
