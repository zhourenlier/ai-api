package model

// SmsSendInput 表示统一幂等短信发送接口的领域输入参数。
type SmsSendInput struct {
	Phone          string
	Scene          string
	IdempotencyKey string
	CaptchaTicket  string
	DeviceCode     string
	SkipCaptcha    bool
	UserID         int
}

// SmsSendResult 表示统一短信发送受理后的响应结果（含幂等复用后的原 messageId 与剩余冷却秒数）。
type SmsSendResult struct {
	MessageID       string
	Scene           string
	CooldownSeconds int
	ExpireSeconds   int
}

// UserPhoneLoginInput 表示客户端手机号验证码登录的领域输入参数。
type UserPhoneLoginInput struct {
	Phone         string
	Code          string
	DeviceCode    string
	Os            int
	IP            string
	UserAgent     string
	SkipRateLimit bool
}
