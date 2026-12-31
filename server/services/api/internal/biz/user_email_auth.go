package biz

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"math/big"
	"strings"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/api/model"
)

// LoginByEmail 核验并消费 login 场景邮箱验证码，对未注册邮箱自动创建账号，再按设备上限签发双 Token。
func (u *UserUsecase) LoginByEmail(ctx context.Context, target model.ProductTarget, input model.UserEmailLoginInput, requestID string) (model.UserLoginResult, error) {
	addr, msg := sharedmodel.ValidateEmail(input.Email)
	if msg != "" {
		return model.UserLoginResult{}, model.NewError(model.ErrorInvalid, "INVALID_EMAIL", msg)
	}
	code, msg := sharedmodel.ValidateEmailCode(input.Code)
	if msg != "" {
		return model.UserLoginResult{}, model.NewError(model.ErrorInvalid, "INVALID_EMAIL_CODE", msg)
	}
	deviceCode := strings.TrimSpace(input.DeviceCode)
	if deviceCode == "" {
		return model.UserLoginResult{}, model.NewError(model.ErrorInvalid, "DEVICE_CODE_REQUIRED", "请求头缺少设备标识 X-Device-Code")
	}
	if u.email == nil || u.issuer == nil || u.sessions == nil {
		return model.UserLoginResult{}, model.NewError(model.ErrorInternal, "AUTH_UNAVAILABLE", "登录服务暂不可用")
	}
	if err := u.rateGuard.Check(ctx, target.ID, "user_login_email", "email", addr, input.SkipRateLimit); err != nil {
		return model.UserLoginResult{}, err
	}
	if err := u.email.VerifyAndConsume(ctx, target.ID, sharedmodel.EmailSceneLogin, addr, code); err != nil {
		return model.UserLoginResult{}, err
	}
	user, created, err := u.findOrCreateEmailUser(ctx, target, addr)
	if err != nil {
		return model.UserLoginResult{}, err
	}
	if created {
		slog.Info("email.login.user_auto_created",
			"product_id", target.ID,
			"user_id", user.ID,
			"request_id", requestID,
		)
	}
	return u.IssueOAuthLoginSession(ctx, target, user, created, loginSessionIssueInput{
		DeviceCode: deviceCode,
		Os:         sharedmodel.NormalizeDeviceOs(input.Os),
		IP:         input.IP,
		UserAgent:  input.UserAgent,
		LoginWay:   sharedmodel.UserRegisterWayEmail,
	}, requestID)
}

// BindEmail 核验并消费 bind 场景邮箱验证码，支持当前登录用户首次绑定或直接覆盖换绑邮箱并记录操作日志。
func (u *UserUsecase) BindEmail(ctx context.Context, target model.ProductTarget, userID int, input model.UserEmailBindInput) (model.User, error) {
	if userID <= 0 {
		return model.User{}, model.NewError(model.ErrorUnauthorized, "UNAUTHORIZED", "请先登录后再绑定邮箱")
	}
	addr, msg := sharedmodel.ValidateEmail(input.Email)
	if msg != "" {
		return model.User{}, model.NewError(model.ErrorInvalid, "INVALID_EMAIL", msg)
	}
	code, msg := sharedmodel.ValidateEmailCode(input.Code)
	if msg != "" {
		return model.User{}, model.NewError(model.ErrorInvalid, "INVALID_EMAIL_CODE", msg)
	}
	if u.email == nil {
		return model.User{}, model.NewError(model.ErrorUnavailable, "EMAIL_SERVICE_UNAVAILABLE", "邮件验证码服务暂不可用")
	}
	if err := u.email.VerifyAndConsume(ctx, target.ID, sharedmodel.EmailSceneBind, addr, code); err != nil {
		return model.User{}, err
	}
	updated, err := u.users.BindEmail(ctx, target.ID, userID, model.UserEmailBindInput{
		Email:        addr,
		IP:           input.IP,
		OperatorType: input.OperatorType,
		ClientID:     input.ClientID,
	})
	if err != nil {
		return model.User{}, err
	}
	if u.cache != nil {
		_ = u.cache.Delete(ctx, rediskeys.ProductUser(target.ID, userID))
	}
	slog.Info("user.email.bound",
		"product_id", target.ID,
		"user_id", userID,
	)
	return updated, nil
}

// findOrCreateEmailUser 按小写邮箱查询产品子库用户；未注册时在分布式锁内双检并自动建号，遇并发唯一冲突自愈回退查询。
func (u *UserUsecase) findOrCreateEmailUser(ctx context.Context, target model.ProductTarget, addr string) (model.User, bool, error) {
	existing, err := u.users.GetByEmail(ctx, target.ID, addr)
	if err == nil {
		return existing, false, nil
	}
	if !isNotFoundError(err) {
		return model.User{}, false, err
	}
	var resolved model.User
	var newlyCreated bool
	lockErr := u.withEmailRegisterLock(ctx, target.ID, addr, func(lockCtx context.Context) error {
		second, getErr := u.users.GetByEmail(lockCtx, target.ID, addr)
		if getErr == nil {
			resolved = second
			return nil
		}
		if !isNotFoundError(getErr) {
			return getErr
		}
		created, createErr := u.createEmailUserWithRetry(lockCtx, target.ID, addr)
		if createErr == nil {
			resolved = created
			newlyCreated = true
			return nil
		}
		if isErrorCode(createErr, "EMAIL_TAKEN") {
			fallback, fbErr := u.users.GetByEmail(lockCtx, target.ID, addr)
			if fbErr == nil {
				resolved = fallback
				return nil
			}
		}
		return createErr
	})
	return resolved, newlyCreated, lockErr
}

// createEmailUserWithRetry 在事务外层生成随机唯一用户名并创建邮箱自动注册账号，遇用户名碰撞最多重试 3 次。
func (u *UserUsecase) createEmailUserWithRetry(ctx context.Context, productID int, addr string) (model.User, error) {
	nickname := defaultEmailNickname(addr)
	for attempt := 0; attempt < 3; attempt++ {
		username, err := generateEmailUsername()
		if err != nil {
			return model.User{}, model.WrapError(model.ErrorInternal, "USER_CREATE_FAILED", "自动注册账号失败", err)
		}
		created, err := u.users.CreateByEmail(ctx, productID, username, nickname, addr)
		if err == nil {
			return created, nil
		}
		if !isErrorCode(err, "USERNAME_TAKEN") {
			return model.User{}, err
		}
	}
	return model.User{}, model.NewError(model.ErrorConflict, "USERNAME_TAKEN", "自动生成用户名冲突，请稍后重试")
}

// withEmailRegisterLock 按产品 ID 与小写邮箱施加短时分布式锁，防止首次并发邮箱验证码登录重复建号。
func (u *UserUsecase) withEmailRegisterLock(ctx context.Context, productID int, addr string, fn func(context.Context) error) error {
	if u.locker == nil {
		return fn(ctx)
	}
	err := u.locker.WithLock(ctx, rediskeys.LockUserEmailRegister(productID, addr), redisx.LockOptions{
		TTL: 5 * time.Second,
	}, fn)
	if errors.Is(err, redisx.ErrLockNotAcquired) {
		return model.NewError(model.ErrorConflict, "REGISTER_IN_PROGRESS", "邮箱正在初始化账号，请稍后重试")
	}
	return err
}

// generateEmailUsername 生成满足全系统用户名正则的随机唯一占位用户名（格式 e_<12位小写字母数字>）。
func generateEmailUsername() (string, error) {
	buf := make([]byte, 12)
	max := big.NewInt(int64(len(phoneUsernameAlphabet)))
	for i := range buf {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		buf[i] = phoneUsernameAlphabet[n.Int64()]
	}
	return "e_" + string(buf), nil
}

// defaultEmailNickname 按邮箱前缀构造默认展示昵称（最长截断至 24 字符）。
func defaultEmailNickname(addr string) string {
	prefix := addr
	if idx := strings.IndexByte(addr, '@'); idx > 0 {
		prefix = addr[:idx]
	}
	runes := []rune(prefix)
	if len(runes) > 16 {
		prefix = string(runes[:16])
	}
	if prefix == "" {
		return "邮箱用户"
	}
	return "邮箱用户_" + prefix
}
