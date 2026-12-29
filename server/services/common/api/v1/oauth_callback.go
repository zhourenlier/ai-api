package v1

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/pkg/paygateway"
)

// OAuthCallbackHandler 承接跨产品第三方网页授权（含微信 JSAPI 静默授权）统一回跳桥请求。
type OAuthCallbackHandler struct {
	tokens *paygateway.PayTokenCodec
}

// NewOAuthCallbackHandler 创建第三方网页授权回跳桥处理器实例。
func NewOAuthCallbackHandler(tokens *paygateway.PayTokenCodec) *OAuthCallbackHandler {
	return &OAuthCallbackHandler{tokens: tokens}
}

// Bridge 承接 GET /oauth/:provider/callback：验签收银台 state 后安全 302 回跳至本服务支付页携带 wx_code。
func (h *OAuthCallbackHandler) Bridge(ctx *gin.Context) {
	provider := strings.ToLower(strings.TrimSpace(ctx.Param("provider")))
	code := strings.TrimSpace(ctx.Query("code"))
	state := strings.TrimSpace(ctx.Query("state"))

	if provider == "wechat" && state != "" && h.tokens != nil {
		parsed, err := h.tokens.VerifyCheckoutOAuthState(state, time.Now().UTC())
		if err != nil || parsed.ProductKey == "" || parsed.OrderNo == "" {
			ctx.String(http.StatusBadRequest, "invalid or expired oauth state")
			return
		}
		target := "/pay/" + url.PathEscape(parsed.ProductKey) + "/" + url.PathEscape(parsed.OrderNo)
		q := url.Values{}
		if parsed.PayToken != "" {
			q.Set("token", parsed.PayToken)
		}
		if code != "" {
			q.Set("wx_code", code)
			q.Set("auto_pay", "wechat")
		}
		if encoded := q.Encode(); encoded != "" {
			target += "?" + encoded
		}
		ctx.Redirect(http.StatusFound, target)
		return
	}

	httpx.Success(ctx, map[string]any{
		"provider": provider,
		"code":     code,
		"state":    state,
	}, "oauth callback bridge ready")
}
