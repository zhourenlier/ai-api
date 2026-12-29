package v1

import (
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	commonmodel "project.com/services/common/model"
)

const maxWebhookBodyBytes = 1 << 20

// WebhookHandler 接收第三方支付与退款平台的原始 HTTP 异步通知。
type WebhookHandler struct {
	service WebhookService
}

// NewWebhookHandler 创建第三方异步通知 HTTP 处理器。
func NewWebhookHandler(service WebhookService) *WebhookHandler {
	return &WebhookHandler{service: service}
}

// PaymentNotify 处理 POST /webhooks/:provider/notify(/:account_code) 第三方支付异步通知。
func (h *WebhookHandler) PaymentNotify(ctx *gin.Context) {
	h.dispatchNotify(ctx, false)
}

// RefundNotify 处理 POST /webhooks/:provider/refund-notify(/:account_code) 第三方退款异步通知。
func (h *WebhookHandler) RefundNotify(ctx *gin.Context) {
	h.dispatchNotify(ctx, true)
}

// dispatchNotify 读取原始请求体与请求头并交由业务层执行验签与状态流转，按原渠道协议返回响应。
func (h *WebhookHandler) dispatchNotify(ctx *gin.Context, isRefund bool) {
	body, err := io.ReadAll(io.LimitReader(ctx.Request.Body, maxWebhookBodyBytes))
	if err != nil {
		ctx.Data(http.StatusBadRequest, "text/plain; charset=utf-8", []byte("failure"))
		return
	}
	headers := make(map[string]string, len(ctx.Request.Header))
	for k, values := range ctx.Request.Header {
		if len(values) > 0 {
			headers[k] = values[0]
		}
	}
	productID := 0
	if rawPID := strings.TrimSpace(ctx.Param("product_id")); rawPID != "" {
		if parsed, parseErr := strconv.Atoi(rawPID); parseErr == nil && parsed > 0 {
			productID = parsed
		}
	}
	res, _ := h.service.HandlePaymentNotify(ctx.Request.Context(), commonmodel.WebhookNotifyRequest{
		Provider:    strings.TrimSpace(ctx.Param("provider")),
		AccountCode: strings.TrimSpace(ctx.Param("account_code")),
		ProductID:   productID,
		IsRefund:    isRefund,
		Headers:     headers,
		Body:        body,
		RawQuery:    ctx.Request.URL.RawQuery,
		ClientIP:    ctx.ClientIP(),
	})
	status := res.HTTPStatus
	if status <= 0 {
		status = http.StatusOK
	}
	contentType := res.ContentType
	if contentType == "" {
		contentType = "text/plain; charset=utf-8"
	}
	ctx.Data(status, contentType, []byte(res.Body))
}
