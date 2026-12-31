package biz

import (
	"context"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"project.com/pkg/totp"
	"project.com/services/admin/model"
)

const (
	totpPendingTTL   = 10 * time.Minute
	totpChallengeTTL = 5 * time.Minute
	totpReplayTTL    = 90 * time.Second
)

// LoginTotp 校验两步登录一次性 Challenge 票据与 6 位谷歌动态验证码，验证通过后签发正式访问令牌。
func (u *AuthUsecase) LoginTotp(ctx context.Context, challengeToken, totpCode string, meta RequestMeta) (model.LoginResult, error) {
	if !u.config.AdminSecurity.IsAdminIPAllowed(meta.IP) {
		u.recordLogin(ctx, model.LoginLogInput{Event: "login_totp", Result: "failure", Reason: "ip_forbidden", RequestID: meta.RequestID, IP: meta.IP, UserAgent: meta.UserAgent})
		return model.LoginResult{}, model.NewError(model.ErrorForbidden, "ADMIN_IP_FORBIDDEN", "当前 IP 不在管理后台白名单内")
	}
	if strings.TrimSpace(challengeToken) == "" || strings.TrimSpace(totpCode) == "" {
		return model.LoginResult{}, model.NewError(model.ErrorInvalid, "INVALID_TOTP_CODE", "请输入 6 位动态验证码")
	}
	if u.security == nil {
		return model.LoginResult{}, model.NewError(model.ErrorUnavailable, "SECURITY_STORE_UNAVAILABLE", "安全验证服务暂不可用")
	}
	adminID, found, err := u.security.ConsumeTOTPChallenge(ctx, challengeToken)
	if err != nil {
		return model.LoginResult{}, model.WrapError(model.ErrorUnavailable, "SECURITY_STORE_UNAVAILABLE", "安全验证服务暂不可用", err)
	}
	if !found {
		return model.LoginResult{}, model.NewError(model.ErrorUnauthenticated, "TOTP_CHALLENGE_EXPIRED", "登录验证已过期，请重新输入账号密码")
	}
	account, err := u.auth.GetAdmin(ctx, adminID)
	if err != nil || account.DeletedAt != nil || account.Status != model.StatusEnabled || !account.TOTPEnabled {
		return model.LoginResult{}, unauthorized()
	}
	if err = u.verifyAccountTOTP(ctx, account, totpCode); err != nil {
		u.handleFailedAttempt(ctx, account.Username, "invalid_totp", meta)
		return model.LoginResult{}, err
	}
	return u.issueAdminSession(ctx, account, meta)
}

// GetMySecurity 查询当前登录管理员的 2FA 绑定态、密码修改周期提醒与全局 IP 白名单状态。
func (u *AuthUsecase) GetMySecurity(ctx context.Context, adminID int) (model.AdminSecurityStatus, error) {
	account, err := u.auth.GetAdmin(ctx, adminID)
	if err != nil {
		return model.AdminSecurityStatus{}, err
	}
	maxAge := u.config.AdminSecurity.Password.MaxAgeDays
	ageDays, expired := computePasswordAge(account.PasswordChangedAt, account.CreatedAt, maxAge, time.Now())
	return model.AdminSecurityStatus{
		TOTPEnabled:        account.TOTPEnabled,
		PasswordChangedAt:  account.PasswordChangedAt,
		PasswordAgeDays:    ageDays,
		PasswordMaxAgeDays: maxAge,
		PasswordExpired:    expired,
		IPWhitelistEnabled: len(u.config.AdminSecurity.IPWhitelist) > 0,
	}, nil
}

// ChangeMyPassword 校验当前密码与新密码复杂度，更新密码哈希并提升令牌版本使其他会话失效。
func (u *AuthUsecase) ChangeMyPassword(ctx context.Context, adminID int, oldPassword, newPassword string) error {
	account, err := u.auth.GetAdmin(ctx, adminID)
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(oldPassword)) != nil {
		return model.NewError(model.ErrorInvalid, "INVALID_OLD_PASSWORD", "当前密码不正确")
	}
	if err = validateAdminPassword(u.config.AdminSecurity.Password, newPassword); err != nil {
		return err
	}
	if oldPassword == newPassword {
		return model.NewError(model.ErrorInvalid, "INVALID_PASSWORD", "新密码不能与当前密码相同")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return model.WrapError(model.ErrorInternal, "PASSWORD_HASH_FAILED", "服务暂时不可用", err)
	}
	return u.auth.UpdatePassword(ctx, adminID, string(hash))
}

// SetupMyTOTP 生成待绑定的 20 字节 Base32 TOTP 密钥并密文暂存至 Redis，返回密钥与 otpauth 扫码 URI。
func (u *AuthUsecase) SetupMyTOTP(ctx context.Context, adminID int) (model.TOTPSetupView, error) {
	account, err := u.auth.GetAdmin(ctx, adminID)
	if err != nil {
		return model.TOTPSetupView{}, err
	}
	if account.TOTPEnabled {
		return model.TOTPSetupView{}, model.NewError(model.ErrorConflict, "TOTP_ALREADY_ENABLED", "当前账号已开启两步验证，如需更换请先解绑")
	}
	if u.security == nil {
		return model.TOTPSetupView{}, model.NewError(model.ErrorUnavailable, "SECURITY_STORE_UNAVAILABLE", "安全验证服务暂不可用")
	}
	secret, err := totp.GenerateSecret()
	if err != nil {
		return model.TOTPSetupView{}, model.WrapError(model.ErrorInternal, "TOTP_SETUP_FAILED", "生成两步验证密钥失败", err)
	}
	cipher := totp.NewCipher(u.config.EffectiveTOTPSecret())
	enc, err := cipher.Encrypt(secret)
	if err != nil {
		return model.TOTPSetupView{}, model.WrapError(model.ErrorInternal, "TOTP_SETUP_FAILED", "加密两步验证密钥失败", err)
	}
	if err = u.security.SavePendingTOTP(ctx, adminID, enc, totpPendingTTL); err != nil {
		return model.TOTPSetupView{}, model.WrapError(model.ErrorUnavailable, "SECURITY_STORE_UNAVAILABLE", "安全验证服务暂不可用", err)
	}
	issuer := u.config.AdminSecurity.TOTP.Issuer
	return model.TOTPSetupView{
		Secret:     secret,
		OTPAuthURI: totp.BuildOTPAuthURI(issuer, account.Username, secret),
		Issuer:     issuer,
	}, nil
}

// EnableMyTOTP 核验暂存密钥对应的首枚 6 位动态验证码，验证通过后将密文持久化并启用 2FA。
func (u *AuthUsecase) EnableMyTOTP(ctx context.Context, adminID int, code string) error {
	if u.security == nil {
		return model.NewError(model.ErrorUnavailable, "SECURITY_STORE_UNAVAILABLE", "安全验证服务暂不可用")
	}
	enc, found, err := u.security.GetPendingTOTP(ctx, adminID)
	if err != nil {
		return model.WrapError(model.ErrorUnavailable, "SECURITY_STORE_UNAVAILABLE", "安全验证服务暂不可用", err)
	}
	if !found {
		return model.NewError(model.ErrorInvalid, "TOTP_SETUP_EXPIRED", "绑定会话已过期，请重新生成二维码")
	}
	cipher := totp.NewCipher(u.config.EffectiveTOTPSecret())
	secret, err := cipher.Decrypt(enc)
	if err != nil {
		return model.WrapError(model.ErrorInternal, "TOTP_DECRYPT_FAILED", "读取绑定密钥失败", err)
	}
	step, ok := totp.VerifyCode(secret, code, time.Now())
	if !ok {
		return model.NewError(model.ErrorInvalid, "INVALID_TOTP_CODE", "动态验证码错误，请核对手机时间后重试")
	}
	if !u.security.MarkTOTPStepUsed(ctx, adminID, step, totpReplayTTL) {
		return model.NewError(model.ErrorInvalid, "TOTP_CODE_REUSED", "该动态验证码已使用，请等待下一组验证码")
	}
	if err = u.auth.UpdateTOTP(ctx, adminID, enc, true); err != nil {
		return err
	}
	u.security.DeletePendingTOTP(ctx, adminID)
	return nil
}

// DisableMyTOTP 校验当前登录密码与 6 位动态验证码后关闭并清空当前管理员的 TOTP 两步验证。
func (u *AuthUsecase) DisableMyTOTP(ctx context.Context, adminID int, password, code string) error {
	account, err := u.auth.GetAdmin(ctx, adminID)
	if err != nil {
		return err
	}
	if !account.TOTPEnabled {
		return model.NewError(model.ErrorConflict, "TOTP_NOT_ENABLED", "当前账号未开启两步验证")
	}
	if bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(password)) != nil {
		return model.NewError(model.ErrorInvalid, "INVALID_PASSWORD", "当前密码不正确")
	}
	if err = u.verifyAccountTOTP(ctx, account, code); err != nil {
		return err
	}
	return u.auth.UpdateTOTP(ctx, adminID, "", false)
}

// verifyAccountTOTP 解密账号已绑定的 TOTP 密文，核验动态码并执行 90 秒步长防重放保护。
func (u *AuthUsecase) verifyAccountTOTP(ctx context.Context, account *model.Admin, code string) error {
	cipher := totp.NewCipher(u.config.EffectiveTOTPSecret())
	secret, err := cipher.Decrypt(account.TOTPSecretEnc)
	if err != nil {
		return model.WrapError(model.ErrorInternal, "TOTP_DECRYPT_FAILED", "两步验证配置异常，请联系超级管理员重置", err)
	}
	step, ok := totp.VerifyCode(secret, code, time.Now())
	if !ok {
		return model.NewError(model.ErrorUnauthenticated, "INVALID_TOTP_CODE", "动态验证码错误")
	}
	if u.security != nil && !u.security.MarkTOTPStepUsed(ctx, account.ID, step, totpReplayTTL) {
		return model.NewError(model.ErrorUnauthenticated, "TOTP_CODE_REUSED", "该动态验证码已使用，请等待下一组验证码")
	}
	return nil
}
