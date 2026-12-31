package biz

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
	"project.com/services/api/internal/repository"
	"project.com/services/api/model"
)

// SMSEventPublisher 定义将短信任务推送到独立 sms 队列（失败自动落主库 Outbox）的窄发布接口。
type SMSEventPublisher interface {
	Publish(ctx context.Context, event messaging.Event, queueMode, productKey string) error
}

// SMSCodeStore 定义短信幂等占位、失败回滚与验证码一次性核验消费的窄存储接口。
type SMSCodeStore interface {
	PrepareSend(ctx context.Context, input redisx.SMSPrepareInput) (redisx.SMSPrepareResult, error)
	RollbackSend(ctx context.Context, input redisx.SMSRollbackInput) error
	VerifyAndConsume(ctx context.Context, productID int, scene, phone, code string, maxAttempts int) (redisx.SMSVerifyStatus, error)
}

// SmsUsecase 负责全系统统一的幂等短信验证码发送（入 sms 队列）与原子核验销毁编排。
type SmsUsecase struct {
	users     repository.UserRepository
	store     SMSCodeStore
	captcha   *CaptchaUsecase
	publisher SMSEventPublisher
	cfg       conf.SMS
	location  *time.Location
	metrics   *observability.Metrics
	rateGuard *IdentityRateGuard
}

// NewSmsUsecase 创建统一短信发送与验证码核验业务用例。
func NewSmsUsecase(
	users repository.UserRepository,
	store SMSCodeStore,
	captcha *CaptchaUsecase,
	publisher SMSEventPublisher,
	cfg *conf.Configs,
	metrics *observability.Metrics,
	rateGuard *IdentityRateGuard,
) *SmsUsecase {
	smsCfg := conf.SMS{
		Provider:           conf.SMSProviderLog,
		CodeLength:         6,
		CodeTTL:            5 * time.Minute,
		ResendCooldown:     60 * time.Second,
		MaxVerifyAttempts:  5,
		DailyLimitPerPhone: 20,
	}
	var loc *time.Location
	if cfg != nil {
		if cfg.SMS.CodeLength >= 4 && cfg.SMS.CodeLength <= 8 {
			smsCfg.CodeLength = cfg.SMS.CodeLength
		}
		if cfg.SMS.CodeTTL > 0 {
			smsCfg.CodeTTL = cfg.SMS.CodeTTL
		}
		if cfg.SMS.ResendCooldown > 0 {
			smsCfg.ResendCooldown = cfg.SMS.ResendCooldown
		}
		if cfg.SMS.MaxVerifyAttempts > 0 {
			smsCfg.MaxVerifyAttempts = cfg.SMS.MaxVerifyAttempts
		}
		if cfg.SMS.DailyLimitPerPhone > 0 {
			smsCfg.DailyLimitPerPhone = cfg.SMS.DailyLimitPerPhone
		}
		if cfg.SMS.Provider != "" {
			smsCfg.Provider = cfg.SMS.Provider
		}
		smsCfg.LogCodeEnabled = cfg.SMS.LogCodeEnabled
		loc = cfg.Analytics.Location()
	}
	if loc == nil {
		loc = time.FixedZone("Asia/Shanghai", 8*3600)
	}
	return &SmsUsecase{
		users:     users,
		store:     store,
		captcha:   captcha,
		publisher: publisher,
		cfg:       smsCfg,
		location:  loc,
		metrics:   metrics,
		rateGuard: rateGuard,
	}
}

// Send 校验手机号、业务场景与幂等/冷却/日配额约束，生成安全随机验证码并推送至独立 sms 队列。
func (u *SmsUsecase) Send(ctx context.Context, target model.ProductTarget, input model.SmsSendInput, requestID string) (model.SmsSendResult, error) {
	phone, msg := sharedmodel.ValidatePhone(input.Phone)
	if msg != "" {
		return model.SmsSendResult{}, model.NewError(model.ErrorInvalid, "INVALID_PHONE", msg)
	}
	scene, msg := sharedmodel.ValidateSmsScene(input.Scene)
	if msg != "" {
		return model.SmsSendResult{}, model.NewError(model.ErrorInvalid, "INVALID_SMS_SCENE", msg)
	}
	idemKey, msg := sharedmodel.ValidateSmsIdempotencyKey(input.IdempotencyKey)
	if msg != "" {
		return model.SmsSendResult{}, model.NewError(model.ErrorInvalid, "INVALID_IDEMPOTENCY_KEY", msg)
	}
	if err := u.checkScenePreconditions(ctx, target.ID, scene, phone, input.UserID); err != nil {
		return model.SmsSendResult{}, err
	}
	if err := u.rateGuard.Check(ctx, target.ID, "sms_send", "phone", phone, input.SkipCaptcha); err != nil {
		return model.SmsSendResult{}, err
	}
	if err := u.captcha.ConsumeTicket(ctx, target.ID, input.DeviceCode, input.CaptchaTicket, input.SkipCaptcha); err != nil {
		return model.SmsSendResult{}, err
	}
	if u.store == nil || u.publisher == nil {
		return model.SmsSendResult{}, model.NewError(model.ErrorUnavailable, "SMS_SERVICE_UNAVAILABLE", "短信服务暂不可用")
	}
	code, err := generateNumericCode(u.cfg.CodeLength)
	if err != nil {
		return model.SmsSendResult{}, model.WrapError(model.ErrorInternal, "SMS_CODE_GENERATE_FAILED", "验证码生成失败", err)
	}
	messageID := uuid.NewString()
	dailyDate := time.Now().In(u.location).Format("20060102")
	expireSeconds := int(u.cfg.CodeTTL / time.Second)
	prep, err := u.store.PrepareSend(ctx, redisx.SMSPrepareInput{
		ProductID:      target.ID,
		Scene:          scene,
		Phone:          phone,
		IdempotencyKey: idemKey,
		MessageID:      messageID,
		Code:           code,
		CodeTTL:        u.cfg.CodeTTL,
		Cooldown:       u.cfg.ResendCooldown,
		DailyLimit:     u.cfg.DailyLimitPerPhone,
		DailyDate:      dailyDate,
	})
	if err != nil {
		return model.SmsSendResult{}, mapSMSStoreError(err)
	}
	switch prep.Status {
	case redisx.SMSPrepareIdempotentHit:
		return model.SmsSendResult{
			MessageID:       prep.MessageID,
			Scene:           scene,
			CooldownSeconds: prep.CooldownSeconds,
			ExpireSeconds:   expireSeconds,
		}, nil
	case redisx.SMSPrepareCooldownActive:
		return model.SmsSendResult{}, model.NewError(model.ErrorConflict, "SMS_SEND_TOO_FREQUENT", fmt.Sprintf("验证码发送过于频繁，请 %d 秒后重试", prep.CooldownSeconds))
	case redisx.SMSPrepareDailyLimit:
		return model.SmsSendResult{}, model.NewError(model.ErrorConflict, "SMS_DAILY_LIMIT_EXCEEDED", "今日短信发送次数已达上限，请明日再试")
	}
	if err := u.publishSMSEvent(ctx, target, smsEventInput{
		MessageID:     messageID,
		RequestID:     requestID,
		Phone:         phone,
		Scene:         scene,
		Code:          code,
		ExpireSeconds: expireSeconds,
	}); err != nil {
		_ = u.store.RollbackSend(ctx, redisx.SMSRollbackInput{
			ProductID:      target.ID,
			Scene:          scene,
			Phone:          phone,
			IdempotencyKey: idemKey,
			MessageID:      messageID,
			DailyDate:      dailyDate,
		})
		return model.SmsSendResult{}, model.WrapError(model.ErrorInternal, "SMS_DISPATCH_FAILED", "短信发送受理失败，请稍后重试", err)
	}
	u.metrics.Increment(observability.SMSSendRequested)
	return model.SmsSendResult{
		MessageID:       messageID,
		Scene:           scene,
		CooldownSeconds: prep.CooldownSeconds,
		ExpireSeconds:   expireSeconds,
	}, nil
}

// VerifyAndConsume 原子校验并一次性销毁指定产品、场景与手机号的短信验证码，失败时返回稳定领域错误码。
func (u *SmsUsecase) VerifyAndConsume(ctx context.Context, productID int, scene, phone, code string) error {
	if u.store == nil {
		return model.NewError(model.ErrorUnavailable, "SMS_SERVICE_UNAVAILABLE", "短信验证码服务暂不可用")
	}
	status, err := u.store.VerifyAndConsume(ctx, productID, scene, phone, code, u.cfg.MaxVerifyAttempts)
	if err != nil {
		return mapSMSStoreError(err)
	}
	switch status {
	case redisx.SMSVerifyOK:
		u.metrics.Increment(observability.SMSCodeVerified)
		return nil
	case redisx.SMSVerifyExpired:
		u.metrics.Increment(observability.SMSCodeVerifyFailures)
		return model.NewError(model.ErrorUnauthorized, "SMS_CODE_EXPIRED", "验证码不存在或已过期，请重新获取")
	case redisx.SMSVerifyTooManyAttempts:
		u.metrics.Increment(observability.SMSCodeVerifyFailures)
		return model.NewError(model.ErrorUnauthorized, "SMS_CODE_TOO_MANY_ATTEMPTS", "验证码错误次数过多，已失效请重新获取")
	default:
		u.metrics.Increment(observability.SMSCodeVerifyFailures)
		return model.NewError(model.ErrorUnauthorized, "SMS_CODE_INVALID", "短信验证码错误")
	}
}

// checkScenePreconditions 按业务场景执行前置校验：bind 场景要求已登录且手机号未被其他用户占用。
func (u *SmsUsecase) checkScenePreconditions(ctx context.Context, productID int, scene, phone string, userID int) error {
	if scene != sharedmodel.SmsSceneBind {
		return nil
	}
	if userID <= 0 {
		return model.NewError(model.ErrorUnauthorized, "UNAUTHORIZED", "绑定手机号场景请先登录")
	}
	if u.users == nil {
		return nil
	}
	existing, err := u.users.GetByPhone(ctx, productID, phone)
	if err != nil {
		if typed, ok := model.AsError(err); ok && typed.Kind == model.ErrorNotFound {
			return nil
		}
		return err
	}
	if existing.ID > 0 {
		return model.NewError(model.ErrorConflict, "PHONE_TAKEN", "该手机号已被其他账号绑定")
	}
	return nil
}

type smsEventInput struct {
	MessageID     string
	RequestID     string
	Phone         string
	Scene         string
	Code          string
	ExpireSeconds int
}

// publishSMSEvent 将短信验证码任务编码为统一事件信封并投递至独立 sms 队列（确认失败自动落主库 Outbox）。
func (u *SmsUsecase) publishSMSEvent(ctx context.Context, target model.ProductTarget, input smsEventInput) error {
	payload, err := json.Marshal(messaging.SMSSendPayload{
		ProductKey:    target.Key,
		Phone:         input.Phone,
		Scene:         input.Scene,
		Code:          input.Code,
		ExpireSeconds: input.ExpireSeconds,
	})
	if err != nil {
		return err
	}
	event := messaging.Event{
		ID:            input.MessageID,
		Type:          messaging.EventSMSSendRequested,
		Version:       1,
		OccurredAt:    time.Now(),
		CorrelationID: input.RequestID,
		ProductID:     target.ID,
		Payload:       payload,
	}
	return u.publisher.Publish(ctx, event, target.QueueMode, target.Key)
}

// generateNumericCode 使用密码学安全随机数生成指定位数的纯数字短信验证码。
func generateNumericCode(length int) (string, error) {
	if length < 4 || length > 8 {
		length = 6
	}
	digits := make([]byte, length)
	ten := big.NewInt(10)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, ten)
		if err != nil {
			return "", err
		}
		digits[i] = byte('0' + n.Int64())
	}
	return string(digits), nil
}

// mapSMSStoreError 将 Redis 短信存储底层错误映射为面向客户端的稳定领域错误。
func mapSMSStoreError(err error) error {
	if errors.Is(err, redisx.ErrRedisUnavailable) {
		return model.WrapError(model.ErrorUnavailable, "SMS_SERVICE_UNAVAILABLE", "短信验证码服务暂不可用，请稍后重试", err)
	}
	return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
}
