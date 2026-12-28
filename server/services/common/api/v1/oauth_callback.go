package v1

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
)

// OAuthCallbackHandler 预留跨产品第三方网页登录（如微信开放平台/公众号授权）统一回跳桥处理器。
type OAuthCallbackHandler struct{}

// NewOAuthCallbackHandler 创建第三方网页授权回跳桥处理器实例。
func NewOAuthCallbackHandler() *OAuthCallbackHandler {
	return &OAuthCallbackHandler{}
}

// Bridge 承接 GET /oauth/:provider/callback 授权回跳请求（预留槽位，后续接入微信 JSAPI 静默授权与跨产品回跳）。
func (h *OAuthCallbackHandler) Bridge(ctx *gin.Context) {
	provider := strings.TrimSpace(ctx.Param("provider"))
	httpx.Success(ctx, map[string]any{
		"provider": provider,
		"code":     strings.TrimSpace(ctx.Query("code")),
		"state":    strings.TrimSpace(ctx.Query("state")),
	}, "oauth callback bridge ready")
	ctx.Status(http.StatusOK)
}
