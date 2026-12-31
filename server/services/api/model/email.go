package model

// EmailSendInput 描述统一幂等邮件验证码发送接口的领域输入参数。
type EmailSendInput struct {
	Email          string
	Scene          string
	IdempotencyKey string
	CaptchaTicket  string
	DeviceCode     string
	SkipCaptcha    bool
	UserID         int
}

// EmailSendResult 描述邮件验证码受理入队后的标准响应载荷。
type EmailSendResult struct {
	MessageID       string `json:"messageId"`
	Scene           string `json:"scene"`
	CooldownSeconds int    `json:"cooldownSeconds"`
	ExpireSeconds   int    `json:"expireSeconds"`
}

// UserEmailLoginInput 描述邮箱验证码登录（未注册自动建号）的领域输入参数。
type UserEmailLoginInput struct {
	Email         string
	Code          string
	DeviceCode    string
	Os            int
	IP            string
	UserAgent     string
	SkipRateLimit bool
}

// UserEmailBindInput 描述已登录用户首次绑定或覆盖换绑邮箱的领域输入参数。
type UserEmailBindInput struct {
	Email        string
	Code         string
	IP           string
	OperatorType int
	ClientID     string
}
