package v1

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/api/model"
	"project.com/services/common"
)

type smsSendRequest struct {
	Phone          string `json:"phone"`
	Scene          string `json:"scene"`
	IdempotencyKey string `json:"idempotencyKey"`
	CaptchaTicket  string `json:"captchaTicket"`
}

type smsSendResponse struct {
	MessageID       string `json:"messageId"`
	Scene           string `json:"scene"`
	CooldownSeconds int    `json:"cooldownSeconds"`
	ExpireSeconds   int    `json:"expireSeconds"`
}

// SmsServer 处理用户端统一幂等短信验证码发送 HTTP 接口。
type SmsServer struct{ sms SmsService }

// NewSmsServer 创建用户端短信发送 HTTP Handler。
func NewSmsServer(sms SmsService) *SmsServer {
	return &SmsServer{sms: sms}
}

// Send 受理统一短信验证码发送请求（必传手机号与场景类型；bind 场景需携带登录态），异步推入独立 sms 队列。
func (s *SmsServer) Send(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body smsSendRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	var userID int
	var skipCaptcha bool
	if principal, authed := common.GetUserPrincipal(ctx); authed {
		if principal.UserID > 0 {
			userID = principal.UserID
		}
		skipCaptcha = principal.Internal
	}
	requestID, _ := ctx.Get(httpx.RequestIDKey)
	requestIDValue, _ := requestID.(string)
	result, err := s.sms.Send(ctx.Request.Context(), productTarget(prod), model.SmsSendInput{
		Phone:          body.Phone,
		Scene:          body.Scene,
		IdempotencyKey: body.IdempotencyKey,
		CaptchaTicket:  body.CaptchaTicket,
		DeviceCode:     common.GetDeviceCode(ctx),
		SkipCaptcha:    skipCaptcha,
		UserID:         userID,
	}, requestIDValue)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, smsSendResponse{
		MessageID:       result.MessageID,
		Scene:           result.Scene,
		CooldownSeconds: result.CooldownSeconds,
		ExpireSeconds:   result.ExpireSeconds,
	}, "sms code accepted")
}
