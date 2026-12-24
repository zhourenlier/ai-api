package biz

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"project.com/conf"
	"project.com/pkg/captcha"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
	"project.com/services/api/model"
)

// SlideCaptchaGenerator 定义滑动拼图生成与像素容差比对的窄接口，便于业务层解耦与单测。
type SlideCaptchaGenerator interface {
	Generate() (captcha.SlideChallenge, error)
	CheckPoint(x, y, targetX, targetY, tolerance int) bool
}

// SlideCaptchaStore 定义滑动拼图挑战坐标与一次性核验票据的 Redis 原子存储窄接口。
type SlideCaptchaStore interface {
	SaveChallenge(ctx context.Context, productID int, deviceCode, captchaID string, point redisx.SlideChallengePoint, ttl time.Duration) error
	ConsumeChallenge(ctx context.Context, productID int, deviceCode, captchaID string) (redisx.SlideChallengePoint, bool, error)
	SaveTicket(ctx context.Context, productID int, deviceCode, ticket string, ttl time.Duration) error
	ConsumeTicket(ctx context.Context, productID int, deviceCode, ticket string) (bool, error)
}

// CaptchaUsecase 负责滑动拼图挑战生成、坐标一次性核验签发票据，以及下游防刷接口的票据消费校验。
type CaptchaUsecase struct {
	generator SlideCaptchaGenerator
	store     SlideCaptchaStore
	enabled   bool
	cfg       conf.Captcha
	metrics   *observability.Metrics
}

// NewCaptchaUsecase 创建滑动拼图验证码业务用例。
func NewCaptchaUsecase(
	generator SlideCaptchaGenerator,
	store SlideCaptchaStore,
	cfg *conf.Configs,
	metrics *observability.Metrics,
) *CaptchaUsecase {
	captchaCfg := conf.Captcha{
		ChallengeTTL: 2 * time.Minute,
		TicketTTL:    2 * time.Minute,
		TolerancePx:  5,
	}
	enabled := true
	if cfg != nil {
		enabled = cfg.Captcha.IsEnabled()
		if cfg.Captcha.ChallengeTTL > 0 {
			captchaCfg.ChallengeTTL = cfg.Captcha.ChallengeTTL
		}
		if cfg.Captcha.TicketTTL > 0 {
			captchaCfg.TicketTTL = cfg.Captcha.TicketTTL
		}
		if cfg.Captcha.TolerancePx > 0 && cfg.Captcha.TolerancePx <= 30 {
			captchaCfg.TolerancePx = cfg.Captcha.TolerancePx
		}
	}
	return &CaptchaUsecase{
		generator: generator,
		store:     store,
		enabled:   enabled,
		cfg:       captchaCfg,
		metrics:   metrics,
	}
}

// CreateSlide 生成滑动拼图挑战底图与滑块图，并将真实目标坐标按产品与设备绑定写入 Redis。
func (u *CaptchaUsecase) CreateSlide(ctx context.Context, target model.ProductTarget, deviceCode string) (model.SlideCaptchaChallenge, error) {
	cleanedDevice := strings.TrimSpace(deviceCode)
	if cleanedDevice == "" {
		return model.SlideCaptchaChallenge{}, model.NewError(model.ErrorInvalid, "DEVICE_CODE_REQUIRED", "请求头缺少设备标识 X-Device-Code")
	}
	if u.generator == nil || u.store == nil {
		return model.SlideCaptchaChallenge{}, model.NewError(model.ErrorUnavailable, "CAPTCHA_SERVICE_UNAVAILABLE", "人机验证服务暂不可用")
	}
	challenge, err := u.generator.Generate()
	if err != nil {
		return model.SlideCaptchaChallenge{}, model.WrapError(model.ErrorInternal, "CAPTCHA_GENERATE_FAILED", "滑动拼图生成失败", err)
	}
	captchaID := uuid.NewString()
	if err := u.store.SaveChallenge(ctx, target.ID, cleanedDevice, captchaID, redisx.SlideChallengePoint{
		X: challenge.TargetX,
		Y: challenge.TargetY,
	}, u.cfg.ChallengeTTL); err != nil {
		return model.SlideCaptchaChallenge{}, mapCaptchaStoreError(err)
	}
	u.metrics.Increment(observability.CaptchaGenerated)
	return model.SlideCaptchaChallenge{
		CaptchaID:     captchaID,
		ImageBase64:   challenge.ImageBase64,
		ThumbBase64:   challenge.ThumbBase64,
		TileX:         challenge.TileX,
		TileY:         challenge.TileY,
		TileWidth:     challenge.TileWidth,
		TileHeight:    challenge.TileHeight,
		MasterWidth:   challenge.MasterWidth,
		MasterHeight:  challenge.MasterHeight,
		ExpireSeconds: int(u.cfg.ChallengeTTL / time.Second),
	}, nil
}

// VerifySlide 原子取出并销毁挑战坐标，在允许误差范围内验证通过后签发一次性短时效票据 captchaTicket。
func (u *CaptchaUsecase) VerifySlide(ctx context.Context, target model.ProductTarget, input model.SlideCaptchaVerifyInput) (model.SlideCaptchaVerifyResult, error) {
	captchaID := strings.TrimSpace(input.CaptchaID)
	deviceCode := strings.TrimSpace(input.DeviceCode)
	if captchaID == "" {
		return model.SlideCaptchaVerifyResult{}, model.NewError(model.ErrorInvalid, "CAPTCHA_INVALID", "拼图验证标识不能为空")
	}
	if deviceCode == "" {
		return model.SlideCaptchaVerifyResult{}, model.NewError(model.ErrorInvalid, "DEVICE_CODE_REQUIRED", "请求头缺少设备标识 X-Device-Code")
	}
	if u.generator == nil || u.store == nil {
		return model.SlideCaptchaVerifyResult{}, model.NewError(model.ErrorUnavailable, "CAPTCHA_SERVICE_UNAVAILABLE", "人机验证服务暂不可用")
	}
	point, found, err := u.store.ConsumeChallenge(ctx, target.ID, deviceCode, captchaID)
	if err != nil {
		return model.SlideCaptchaVerifyResult{}, mapCaptchaStoreError(err)
	}
	if !found {
		u.metrics.Increment(observability.CaptchaVerifyFailures)
		return model.SlideCaptchaVerifyResult{}, model.NewError(model.ErrorUnauthorized, "CAPTCHA_EXPIRED", "拼图验证码已过期或已被使用，请刷新重试")
	}
	if !u.generator.CheckPoint(input.X, input.Y, point.X, point.Y, u.cfg.TolerancePx) {
		u.metrics.Increment(observability.CaptchaVerifyFailures)
		return model.SlideCaptchaVerifyResult{}, model.NewError(model.ErrorUnauthorized, "CAPTCHA_INVALID", "拼图位置未对齐，请重试")
	}
	ticket := uuid.NewString()
	if err := u.store.SaveTicket(ctx, target.ID, deviceCode, ticket, u.cfg.TicketTTL); err != nil {
		return model.SlideCaptchaVerifyResult{}, mapCaptchaStoreError(err)
	}
	u.metrics.Increment(observability.CaptchaVerified)
	return model.SlideCaptchaVerifyResult{
		CaptchaTicket: ticket,
		ExpireSeconds: int(u.cfg.TicketTTL / time.Second),
	}, nil
}

// ConsumeTicket 核验并一次性销毁发短信等高敏接口提交的滑动拼图票据；关闭开关或内部 sysKey 调用时自动豁免。
func (u *CaptchaUsecase) ConsumeTicket(ctx context.Context, productID int, deviceCode, ticket string, skipCaptcha bool) error {
	if u == nil || !u.enabled || skipCaptcha {
		return nil
	}
	cleanedTicket := strings.TrimSpace(ticket)
	if cleanedTicket == "" {
		return model.NewError(model.ErrorInvalid, "CAPTCHA_REQUIRED", "请先完成滑动拼图验证")
	}
	cleanedDevice := strings.TrimSpace(deviceCode)
	if cleanedDevice == "" {
		return model.NewError(model.ErrorInvalid, "DEVICE_CODE_REQUIRED", "请求头缺少设备标识 X-Device-Code")
	}
	if u.store == nil {
		return model.NewError(model.ErrorUnavailable, "CAPTCHA_SERVICE_UNAVAILABLE", "人机验证服务暂不可用")
	}
	valid, err := u.store.ConsumeTicket(ctx, productID, cleanedDevice, cleanedTicket)
	if err != nil {
		return mapCaptchaStoreError(err)
	}
	if !valid {
		u.metrics.Increment(observability.CaptchaVerifyFailures)
		return model.NewError(model.ErrorUnauthorized, "CAPTCHA_INVALID", "人机验证票据无效或已过期，请重新完成拼图验证")
	}
	return nil
}

// mapCaptchaStoreError 将 Redis 拼图存储错误映射为稳定的领域错误。
func mapCaptchaStoreError(err error) error {
	if errors.Is(err, redisx.ErrRedisUnavailable) {
		return model.WrapError(model.ErrorUnavailable, "CAPTCHA_SERVICE_UNAVAILABLE", "人机验证服务暂不可用，请稍后重试", err)
	}
	return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
}
