// Package v1 负责用户端 HTTP 请求绑定、上下文读取与公开响应 DTO 转换。
package v1

import (
	"context"

	"github.com/google/wire"
	"project.com/services/api/model"
)

// AuthConfigService 定义用户端公开认证与注册开关查询的窄业务接口。
type AuthConfigService interface {
	GetConfig(ctx context.Context, target model.ProductTarget) (model.AuthConfig, error)
}

// UserService 定义用户端用户注册、双 Token 登录/刷新/退出、资料维护、改密与注销的窄业务接口。
type UserService interface {
	Register(ctx context.Context, target model.ProductTarget, input model.UserRegisterInput, requestID string) (model.User, error)
	Login(ctx context.Context, target model.ProductTarget, input model.UserLoginInput) (model.UserLoginResult, error)
	LoginByPhone(ctx context.Context, target model.ProductTarget, input model.UserPhoneLoginInput, requestID string) (model.UserLoginResult, error)
	LoginByEmail(ctx context.Context, target model.ProductTarget, input model.UserEmailLoginInput, requestID string) (model.UserLoginResult, error)
	RefreshToken(ctx context.Context, target model.ProductTarget, input model.UserRefreshInput) (model.UserTokenPair, error)
	Logout(ctx context.Context, target model.ProductTarget, userID int, sessionID string) error
	Get(ctx context.Context, target model.ProductTarget, userID int) (model.User, error)
	UpdateProfile(ctx context.Context, target model.ProductTarget, userID int, input model.UserProfileUpdateInput) (model.User, error)
	BindEmail(ctx context.Context, target model.ProductTarget, userID int, input model.UserEmailBindInput) (model.User, error)
	ChangePassword(ctx context.Context, target model.ProductTarget, userID int, input model.UserPasswordChangeInput) error
	CancelSelf(ctx context.Context, target model.ProductTarget, userID int, input model.UserCancelInput) error
}

// SmsService 定义用户端统一幂等短信验证码发送的窄业务接口。
type SmsService interface {
	Send(ctx context.Context, target model.ProductTarget, input model.SmsSendInput, requestID string) (model.SmsSendResult, error)
}

// EmailService 定义用户端统一幂等邮件验证码发送的窄业务接口。
type EmailService interface {
	Send(ctx context.Context, target model.ProductTarget, input model.EmailSendInput, requestID string) (model.EmailSendResult, error)
}

// CaptchaService 定义用户端滑动拼图验证码生成与坐标核验的窄业务接口。
type CaptchaService interface {
	CreateSlide(ctx context.Context, target model.ProductTarget, deviceCode string) (model.SlideCaptchaChallenge, error)
	VerifySlide(ctx context.Context, target model.ProductTarget, input model.SlideCaptchaVerifyInput) (model.SlideCaptchaVerifyResult, error)
}

// EventService 定义用户端推广渠道事件上报的窄业务接口。
type EventService interface {
	Report(ctx context.Context, target model.ProductTarget, input model.SourceEventReportInput, requestID string) (model.SourceEventReportResult, error)
}

// StorageService 定义用户端对象存储直传签名的窄业务接口。
type StorageService interface {
	CreateUploadSign(ctx context.Context, target model.ProductTarget, userID int, input model.UploadSignInput) (model.UploadSignResult, error)
}

// Servers 聚合用户端全部模块的 HTTP Handler 供路由注册使用。
type Servers struct {
	AuthConfig *AuthConfigServer
	Captcha    *CaptchaServer
	Sms        *SmsServer
	Email      *EmailServer
	User       *UserServer
	OAuth      *OAuthServer
	Event      *EventServer
	Crypto     *CryptoServer
	Storage    *StorageServer
}

// NewServers 聚合用户端 HTTP Handler 实例。
func NewServers(authConfig *AuthConfigServer, captcha *CaptchaServer, sms *SmsServer, email *EmailServer, user *UserServer, oauth *OAuthServer, event *EventServer, crypto *CryptoServer, storage *StorageServer) *Servers {
	return &Servers{AuthConfig: authConfig, Captcha: captcha, Sms: sms, Email: email, User: user, OAuth: oauth, Event: event, Crypto: crypto, Storage: storage}
}

// ProviderSet 聚合用户端 HTTP Handler 构造器供 Wire 注入使用。
var ProviderSet = wire.NewSet(NewAuthConfigServer, NewCaptchaServer, NewSmsServer, NewEmailServer, NewUserServer, NewOAuthServer, NewEventServer, NewCryptoServer, NewStorageServer, NewServers)
