package biz

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"strings"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/api/model"
)

const phoneUsernameAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

// LoginByPhone 核验并消费 login 场景短信验证码，对未注册手机号自动创建账号，再按设备上限签发双 Token。
func (u *UserUsecase) LoginByPhone(ctx context.Context, target model.ProductTarget, input model.UserPhoneLoginInput, requestID string) (model.UserLoginResult, error) {
	phone, msg := sharedmodel.ValidatePhone(input.Phone)
	if msg != "" {
		return model.UserLoginResult{}, model.NewError(model.ErrorInvalid, "INVALID_PHONE", msg)
	}
	code, msg := sharedmodel.ValidateSmsCode(input.Code)
	if msg != "" {
		return model.UserLoginResult{}, model.NewError(model.ErrorInvalid, "INVALID_SMS_CODE", msg)
	}
	deviceCode := strings.TrimSpace(input.DeviceCode)
	if deviceCode == "" {
		return model.UserLoginResult{}, model.NewError(model.ErrorInvalid, "DEVICE_CODE_REQUIRED", "请求头缺少设备标识 X-Device-Code")
	}
	if u.sms == nil || u.issuer == nil || u.sessions == nil {
		return model.UserLoginResult{}, model.NewError(model.ErrorInternal, "AUTH_UNAVAILABLE", "登录服务暂不可用")
	}
	if err := u.rateGuard.Check(ctx, target.ID, "user_login_phone", "phone", phone, input.SkipRateLimit); err != nil {
		return model.UserLoginResult{}, err
	}
	if err := u.sms.VerifyAndConsume(ctx, target.ID, sharedmodel.SmsSceneLogin, phone, code); err != nil {
		return model.UserLoginResult{}, err
	}
	user, created, err := u.findOrCreatePhoneUser(ctx, target, phone)
	if err != nil {
		return model.UserLoginResult{}, err
	}
	if created {
		u.publishUserRegistered(ctx, target, user, requestID)
	}
	if user.Status == model.UserStatusCancelled {
		return model.UserLoginResult{}, model.NewError(model.ErrorConflict, "USER_CANCELLED", "该账号已注销")
	}
	if user.Status != model.UserStatusEnabled {
		return model.UserLoginResult{}, model.NewError(model.ErrorForbidden, "USER_DISABLED", "该账号已被停用")
	}
	maxDevices := sharedmodel.DefaultAuthMaxDevices
	if u.authConfig != nil {
		setting, err := u.authConfig.GetSetting(ctx, target.ID)
		if err != nil {
			return model.UserLoginResult{}, err
		}
		maxDevices = setting.MaxDevices
	}
	return u.issueLoginSession(ctx, target, user, loginSessionIssueInput{
		DeviceCode: deviceCode,
		Os:         sharedmodel.NormalizeDeviceOs(input.Os),
		IP:         input.IP,
		UserAgent:  input.UserAgent,
		LoginWay:   sharedmodel.UserRegisterWayPhone,
		MaxDevices: maxDevices,
	})
}

// findOrCreatePhoneUser 按手机号查询产品子库用户；未注册时在分布式锁内双检并自动建号，遇并发唯一冲突自愈回退查询。
func (u *UserUsecase) findOrCreatePhoneUser(ctx context.Context, target model.ProductTarget, phone string) (model.User, bool, error) {
	existing, err := u.users.GetByPhone(ctx, target.ID, phone)
	if err == nil {
		return existing, false, nil
	}
	if !isNotFoundError(err) {
		return model.User{}, false, err
	}
	var resolved model.User
	var newlyCreated bool
	lockErr := u.withPhoneRegisterLock(ctx, target.ID, phone, func(lockCtx context.Context) error {
		second, getErr := u.users.GetByPhone(lockCtx, target.ID, phone)
		if getErr == nil {
			resolved = second
			return nil
		}
		if !isNotFoundError(getErr) {
			return getErr
		}
		created, createErr := u.createPhoneUserWithRetry(lockCtx, target.ID, phone)
		if createErr == nil {
			resolved = created
			newlyCreated = true
			return nil
		}
		if isErrorCode(createErr, "PHONE_TAKEN") {
			fallback, fbErr := u.users.GetByPhone(lockCtx, target.ID, phone)
			if fbErr == nil {
				resolved = fallback
				return nil
			}
		}
		return createErr
	})
	return resolved, newlyCreated, lockErr
}

// createPhoneUserWithRetry 生成随机唯一用户名并创建手机号自动注册账号，遇用户名碰撞最多重试 3 次。
func (u *UserUsecase) createPhoneUserWithRetry(ctx context.Context, productID int, phone string) (model.User, error) {
	nickname := defaultPhoneNickname(phone)
	for attempt := 0; attempt < 3; attempt++ {
		username, err := generatePhoneUsername()
		if err != nil {
			return model.User{}, model.WrapError(model.ErrorInternal, "USER_CREATE_FAILED", "自动注册账号失败", err)
		}
		created, err := u.users.CreateByPhone(ctx, productID, username, nickname, phone)
		if err == nil {
			return created, nil
		}
		if !isErrorCode(err, "USERNAME_TAKEN") {
			return model.User{}, err
		}
	}
	return model.User{}, model.NewError(model.ErrorConflict, "USERNAME_TAKEN", "自动生成用户名冲突，请稍后重试")
}

// withPhoneRegisterLock 按产品 ID 与手机号施加短时分布式锁，防止首次并发验证码登录重复建号。
func (u *UserUsecase) withPhoneRegisterLock(ctx context.Context, productID int, phone string, fn func(context.Context) error) error {
	if u.locker == nil {
		return fn(ctx)
	}
	err := u.locker.WithLock(ctx, rediskeys.LockUserPhoneRegister(productID, phone), redisx.LockOptions{
		TTL: 5 * time.Second,
	}, fn)
	if errors.Is(err, redisx.ErrLockNotAcquired) {
		return model.NewError(model.ErrorConflict, "REGISTER_IN_PROGRESS", "手机号正在初始化账号，请稍后重试")
	}
	return err
}

// generatePhoneUsername 生成满足全系统用户名正则的随机唯一占位用户名（格式 p_<12位小写字母数字>）。
func generatePhoneUsername() (string, error) {
	buf := make([]byte, 12)
	max := big.NewInt(int64(len(phoneUsernameAlphabet)))
	for i := range buf {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		buf[i] = phoneUsernameAlphabet[n.Int64()]
	}
	return "p_" + string(buf), nil
}

// defaultPhoneNickname 按手机号末四位构造默认展示昵称（如 手机用户1234）。
func defaultPhoneNickname(phone string) string {
	if len(phone) <= 4 {
		return "手机用户" + phone
	}
	return "手机用户" + phone[len(phone)-4:]
}

// isNotFoundError 判断领域错误是否属于资源不存在分类。
func isNotFoundError(err error) bool {
	typed, ok := model.AsError(err)
	return ok && typed.Kind == model.ErrorNotFound
}

// isErrorCode 判断领域错误是否匹配指定语义错误码。
func isErrorCode(err error, code string) bool {
	typed, ok := model.AsError(err)
	return ok && typed.Code == code
}
