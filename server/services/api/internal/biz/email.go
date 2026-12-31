package biz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// EmailEventPublisher 定义将邮件验证码任务推送到独立 email 队列（失败自动落主库 Outbox）的窄发布接口。
type EmailEventPublisher interface {
	Publish(ctx context.Context, event messaging.Event, queueMode, productKey string) error
}

// EmailCodeStore 定义邮件幂等占位、失败回滚与验证码一次性核验消费的窄存储接口。
type EmailCodeStore interface {
	PrepareSend(ctx context.Context, input redisx.EmailPrepareInput) (redisx.SMSPrepareResult, error)
	RollbackSend(ctx context.Context, input redisx.EmailRollbackInput) error
	VerifyAndConsume(ctx context.Context, productID int, scene, email, code string, maxAttempts int) (redisx.SMSVerifyStatus, error)
}

// EmailUsecase 负责全系统统一的幂等邮件验证码发送（入 email 队列）与原子核验销毁编排。
type EmailUsecase struct {
	users     repository.UserRepository
	store     EmailCodeStore
	captcha   *CaptchaUsecase
	publisher EmailEventPublisher
	cfg       conf.Email
	location  *time.Location
	metrics   *observability.Metrics
	rateGuard *IdentityRateGuard
}

// NewEmailUsecase 创建统一邮件发送与验证码核验业务用例。
func NewEmailUsecase(
	users repository.UserRepository,
	store EmailCodeStore,
	captcha *CaptchaUsecase,
	publisher EmailEventPublisher,
	cfg *conf.Configs,
	metrics *observability.Metrics,
	rateGuard *IdentityRateGuard,
) *EmailUsecase {
	emailCfg := conf.Email{
		Provider:           conf.EmailProviderLog,
		CodeLength:         6,
		CodeTTL:            10 * time.Minute,
		ResendCooldown:     60 * time.Second,
		MaxVerifyAttempts:  5,
		DailyLimitPerEmail: 20,
	}
	var loc *time.Location
	if cfg != nil {
		if cfg.Email.CodeLength >= 4 && cfg.Email.CodeLength <= 8 {
			emailCfg.CodeLength = cfg.Email.CodeLength
		}
		if cfg.Email.CodeTTL > 0 {
			emailCfg.CodeTTL = cfg.Email.CodeTTL
		}
		if cfg.Email.ResendCooldown > 0 {
			emailCfg.ResendCooldown = cfg.Email.ResendCooldown
		}
		if cfg.Email.MaxVerifyAttempts > 0 {
			emailCfg.MaxVerifyAttempts = cfg.Email.MaxVerifyAttempts
		}
		if cfg.Email.DailyLimitPerEmail > 0 {
			emailCfg.DailyLimitPerEmail = cfg.Email.DailyLimitPerEmail
		}
		if cfg.Email.Provider != "" {
			emailCfg.Provider = cfg.Email.Provider
		}
		emailCfg.LogCodeEnabled = cfg.Email.LogCodeEnabled
		loc = cfg.Analytics.Location()
	}
	if loc == nil {
		loc = time.FixedZone("Asia/Shanghai", 8*3600)
	}
	return &EmailUsecase{
		users:     users,
		store:     store,
		captcha:   captcha,
		publisher: publisher,
		cfg:       emailCfg,
		location:  loc,
		metrics:   metrics,
		rateGuard: rateGuard,
	}
}

// Send 校验小写归一化邮箱、业务场景、滑动拼图票据与幂等/冷却/日配额约束，生成随机验证码并投递至独立 email 队列。
func (u *EmailUsecase) Send(ctx context.Context, target model.ProductTarget, input model.EmailSendInput, requestID string) (model.EmailSendResult, error) {
	addr, msg := sharedmodel.ValidateEmail(input.Email)
	if msg != "" {
		return model.EmailSendResult{}, model.NewError(model.ErrorInvalid, "INVALID_EMAIL", msg)
	}
	scene, msg := sharedmodel.ValidateEmailScene(input.Scene)
	if msg != "" {
		return model.EmailSendResult{}, model.NewError(model.ErrorInvalid, "INVALID_EMAIL_SCENE", msg)
	}
	idemKey, msg := sharedmodel.ValidateEmailIdempotencyKey(input.IdempotencyKey)
	if msg != "" {
		return model.EmailSendResult{}, model.NewError(model.ErrorInvalid, "INVALID_IDEMPOTENCY_KEY", msg)
	}
	if err := u.checkScenePreconditions(ctx, target.ID, scene, addr, input.UserID); err != nil {
		return model.EmailSendResult{}, err
	}
	if err := u.rateGuard.Check(ctx, target.ID, "email_send", "email", addr, input.SkipCaptcha); err != nil {
		return model.EmailSendResult{}, err
	}
	if err := u.captcha.ConsumeTicket(ctx, target.ID, input.DeviceCode, input.CaptchaTicket, input.SkipCaptcha); err != nil {
		return model.EmailSendResult{}, err
	}
	if u.store == nil || u.publisher == nil {
		return model.EmailSendResult{}, model.NewError(model.ErrorUnavailable, "EMAIL_SERVICE_UNAVAILABLE", "邮件验证码服务暂不可用")
	}
	code, err := generateNumericCode(u.cfg.CodeLength)
	if err != nil {
		return model.EmailSendResult{}, model.WrapError(model.ErrorInternal, "EMAIL_CODE_GENERATE_FAILED", "验证码生成失败", err)
	}
	messageID := uuid.NewString()
	dailyDate := time.Now().In(u.location).Format("20060102")
	expireSeconds := int(u.cfg.CodeTTL / time.Second)
	prep, err := u.store.PrepareSend(ctx, redisx.EmailPrepareInput{
		ProductID:      target.ID,
		Scene:          scene,
		Email:          addr,
		IdempotencyKey: idemKey,
		MessageID:      messageID,
		Code:           code,
		CodeTTL:        u.cfg.CodeTTL,
		Cooldown:       u.cfg.ResendCooldown,
		DailyLimit:     u.cfg.DailyLimitPerEmail,
		DailyDate:      dailyDate,
	})
	if err != nil {
		return model.EmailSendResult{}, mapEmailStoreError(err)
	}
	switch prep.Status {
	case redisx.SMSPrepareIdempotentHit:
		return model.EmailSendResult{
			MessageID:       prep.MessageID,
			Scene:           scene,
			CooldownSeconds: prep.CooldownSeconds,
			ExpireSeconds:   expireSeconds,
		}, nil
	case redisx.SMSPrepareCooldownActive:
		return model.EmailSendResult{}, model.NewError(model.ErrorConflict, "EMAIL_SEND_TOO_FREQUENT", fmt.Sprintf("验证码发送过于频繁，请 %d 秒后重试", prep.CooldownSeconds))
	case redisx.SMSPrepareDailyLimit:
		return model.EmailSendResult{}, model.NewError(model.ErrorConflict, "EMAIL_DAILY_LIMIT_EXCEEDED", "今日邮件发送次数已达上限，请明日再试")
	}
	if err := u.publishEmailEvent(ctx, target, emailEventInput{
		MessageID:     messageID,
		RequestID:     requestID,
		Email:         addr,
		Scene:         scene,
		Code:          code,
		ExpireSeconds: expireSeconds,
	}); err != nil {
		_ = u.store.RollbackSend(ctx, redisx.EmailRollbackInput{
			ProductID:      target.ID,
			Scene:          scene,
			Email:          addr,
			IdempotencyKey: idemKey,
			MessageID:      messageID,
			DailyDate:      dailyDate,
		})
		return model.EmailSendResult{}, model.WrapError(model.ErrorInternal, "EMAIL_DISPATCH_FAILED", "邮件发送受理失败，请稍后重试", err)
	}
	u.metrics.Increment(observability.EmailSendRequested)
	return model.EmailSendResult{
		MessageID:       messageID,
		Scene:           scene,
		CooldownSeconds: prep.CooldownSeconds,
		ExpireSeconds:   expireSeconds,
	}, nil
}

// VerifyAndConsume 原子校验并一次性销毁指定产品、场景与小写邮箱的验证码，失败返回稳定领域错误码。
func (u *EmailUsecase) VerifyAndConsume(ctx context.Context, productID int, scene, addr, code string) error {
	if u.store == nil {
		return model.NewError(model.ErrorUnavailable, "EMAIL_SERVICE_UNAVAILABLE", "邮件验证码服务暂不可用")
	}
	status, err := u.store.VerifyAndConsume(ctx, productID, scene, addr, code, u.cfg.MaxVerifyAttempts)
	if err != nil {
		return mapEmailStoreError(err)
	}
	switch status {
	case redisx.SMSVerifyOK:
		u.metrics.Increment(observability.EmailCodeVerified)
		return nil
	case redisx.SMSVerifyExpired:
		u.metrics.Increment(observability.EmailCodeVerifyFailures)
		return model.NewError(model.ErrorUnauthorized, "EMAIL_CODE_EXPIRED", "验证码不存在或已过期，请重新获取")
	case redisx.SMSVerifyTooManyAttempts:
		u.metrics.Increment(observability.EmailCodeVerifyFailures)
		return model.NewError(model.ErrorUnauthorized, "EMAIL_CODE_TOO_MANY_ATTEMPTS", "验证码错误次数过多，已失效请重新获取")
	default:
		u.metrics.Increment(observability.EmailCodeVerifyFailures)
		return model.NewError(model.ErrorUnauthorized, "EMAIL_CODE_INVALID", "邮箱验证码错误")
	}
}

// checkScenePreconditions 按业务场景执行前置校验：bind 场景要求已登录且目标邮箱未被其他账号占用。
func (u *EmailUsecase) checkScenePreconditions(ctx context.Context, productID int, scene, addr string, userID int) error {
	if scene != sharedmodel.EmailSceneBind {
		return nil
	}
	if userID <= 0 {
		return model.NewError(model.ErrorUnauthorized, "UNAUTHORIZED", "绑定邮箱场景请先登录")
	}
	if u.users == nil {
		return nil
	}
	existing, err := u.users.GetByEmail(ctx, productID, addr)
	if err != nil {
		if typed, ok := model.AsError(err); ok && typed.Kind == model.ErrorNotFound {
			return nil
		}
		return err
	}
	if existing.ID > 0 && existing.ID != userID {
		return model.NewError(model.ErrorConflict, "EMAIL_TAKEN", "该邮箱已被其他账号绑定")
	}
	return nil
}

type emailEventInput struct {
	MessageID     string
	RequestID     string
	Email         string
	Scene         string
	Code          string
	ExpireSeconds int
}

// publishEmailEvent 将邮件验证码任务编码为统一事件信封并投递至独立 email 队列（确认失败自动落主库 Outbox）。
func (u *EmailUsecase) publishEmailEvent(ctx context.Context, target model.ProductTarget, input emailEventInput) error {
	payload, err := json.Marshal(messaging.EmailSendPayload{
		ProductKey:    target.Key,
		Email:         input.Email,
		Scene:         input.Scene,
		Code:          input.Code,
		ExpireSeconds: input.ExpireSeconds,
	})
	if err != nil {
		return err
	}
	event := messaging.Event{
		ID:            input.MessageID,
		Type:          messaging.EventEmailSendRequested,
		Version:       1,
		OccurredAt:    time.Now(),
		CorrelationID: input.RequestID,
		ProductID:     target.ID,
		Payload:       payload,
	}
	return u.publisher.Publish(ctx, event, target.QueueMode, target.Key)
}

// mapEmailStoreError 将 Redis 邮件存储底层错误映射为面向客户端的稳定领域错误。
func mapEmailStoreError(err error) error {
	if errors.Is(err, redisx.ErrRedisUnavailable) {
		return model.WrapError(model.ErrorUnavailable, "EMAIL_SERVICE_UNAVAILABLE", "邮件验证码服务暂不可用，请稍后重试", err)
	}
	return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
}
