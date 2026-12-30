package v1

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	"project.com/services/api/model"
)

type emailSendRequest struct {
	Email          string `json:"email"`
	Scene          string `json:"scene"`
	IdempotencyKey string `json:"idempotencyKey"`
	CaptchaTicket  string `json:"captchaTicket"`
}

type emailSendResponse struct {
	MessageID       string `json:"messageId"`
	Scene           string `json:"scene"`
	CooldownSeconds int    `json:"cooldownSeconds"`
	ExpireSeconds   int    `json:"expireSeconds"`
}

// EmailServer 处理用户端统一幂等邮件验证码发送 HTTP 接口。
type EmailServer struct {
	email EmailService
}

// NewEmailServer 创建用户端统一邮件发送 HTTP Handler。
func NewEmailServer(email EmailService) *EmailServer {
	return &EmailServer{email: email}
}

// Send 校验邮箱、业务场景与滑动拼图票据，将验证码推送至独立 email 队列并返回受理信息（HTTP 202）。
func (s *EmailServer) Send(ctx *gin.Context) {
	prod, ok := httpmw.RequireProductContext(ctx)
	if !ok {
		return
	}
	var body emailSendRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	requestIDValue := httpx.RequestID(ctx)
	userID := 0
	skipCaptcha := false
	if principal, authed := httpmw.GetUserPrincipal(ctx); authed {
		if principal.UserID > 0 {
			userID = principal.UserID
		}
		if principal.Internal {
			skipCaptcha = true
		}
	}
	res, err := s.email.Send(ctx.Request.Context(), productTarget(prod), model.EmailSendInput{
		Email:          body.Email,
		Scene:          body.Scene,
		IdempotencyKey: body.IdempotencyKey,
		CaptchaTicket:  body.CaptchaTicket,
		DeviceCode:     httpmw.GetDeviceCode(ctx),
		SkipCaptcha:    skipCaptcha,
		UserID:         userID,
	}, requestIDValue)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Accepted(ctx, emailSendResponse{
		MessageID:       res.MessageID,
		Scene:           res.Scene,
		CooldownSeconds: res.CooldownSeconds,
		ExpireSeconds:   res.ExpireSeconds,
	}, "email accepted")
}
