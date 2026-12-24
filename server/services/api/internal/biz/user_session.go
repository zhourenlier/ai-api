package biz

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	sharedmodel "project.com/model"
	"project.com/pkg/auth"
	"project.com/services/api/model"
)

// Login 校验登录开关与凭据，在单事务内按设备上限挤掉最早会话并签发 Access + Refresh 双 Token。
func (u *UserUsecase) Login(ctx context.Context, target model.ProductTarget, input model.UserLoginInput) (model.UserLoginResult, error) {
	maxDevices := sharedmodel.DefaultAuthMaxDevices
	if u.authConfig != nil {
		setting, err := u.authConfig.GetSetting(ctx, target.ID)
		if err != nil {
			return model.UserLoginResult{}, err
		}
		if !setting.PasswordLoginEnabled {
			return model.UserLoginResult{}, model.NewError(model.ErrorForbidden, "LOGIN_DISABLED", "当前产品暂未开放账号密码登录")
		}
		maxDevices = setting.MaxDevices
	}
	username := strings.TrimSpace(input.Username)
	deviceCode := strings.TrimSpace(input.DeviceCode)
	if username == "" || input.Password == "" {
		return model.UserLoginResult{}, model.NewError(model.ErrorInvalid, "INVALID_CREDENTIALS", "用户名和密码不能为空")
	}
	if deviceCode == "" {
		return model.UserLoginResult{}, model.NewError(model.ErrorInvalid, "DEVICE_CODE_REQUIRED", "请求头缺少设备标识 X-Device-Code")
	}
	if u.issuer == nil || u.sessions == nil {
		return model.UserLoginResult{}, model.NewError(model.ErrorInternal, "AUTH_UNAVAILABLE", "登录服务暂不可用")
	}
	record, err := u.users.GetAuthByUsername(ctx, target.ID, username)
	if err != nil {
		if typed, ok := model.AsError(err); ok && typed.Kind == model.ErrorNotFound {
			return model.UserLoginResult{}, model.NewError(model.ErrorUnauthorized, "INVALID_CREDENTIALS", "用户名或密码错误")
		}
		return model.UserLoginResult{}, err
	}
	if record.User.Status == model.UserStatusCancelled {
		return model.UserLoginResult{}, model.NewError(model.ErrorConflict, "USER_CANCELLED", "该账号已注销")
	}
	if record.User.Status != model.UserStatusEnabled {
		return model.UserLoginResult{}, model.NewError(model.ErrorForbidden, "USER_DISABLED", "该账号已被停用")
	}
	if record.PasswordHash == "" || bcrypt.CompareHashAndPassword([]byte(record.PasswordHash), []byte(input.Password)) != nil {
		return model.UserLoginResult{}, model.NewError(model.ErrorUnauthorized, "INVALID_CREDENTIALS", "用户名或密码错误")
	}
	return u.issueLoginSession(ctx, target, record.User, loginSessionIssueInput{
		DeviceCode: deviceCode,
		Os:         sharedmodel.NormalizeDeviceOs(input.Os),
		IP:         input.IP,
		UserAgent:  input.UserAgent,
		LoginWay:   sharedmodel.UserRegisterWayPassword,
		MaxDevices: maxDevices,
	})
}

// loginSessionIssueInput 封装密码登录、手机号登录与第三方登录共用的会话创建与双 Token 签发参数。
type loginSessionIssueInput struct {
	DeviceCode string
	Os         int
	IP         string
	UserAgent  string
	LoginWay   int
	MaxDevices int
}

// IssueOAuthLoginSession 供第三方登录复用统一的用户状态检查、首次建号事件发布、设备挤下线与双 Token 签发逻辑。
func (u *UserUsecase) IssueOAuthLoginSession(
	ctx context.Context,
	target model.ProductTarget,
	user model.User,
	newlyCreated bool,
	input loginSessionIssueInput,
	requestID string,
) (model.UserLoginResult, error) {
	if newlyCreated {
		u.publishUserRegistered(ctx, target, user, requestID)
	}
	if user.Status == model.UserStatusCancelled {
		return model.UserLoginResult{}, model.NewError(model.ErrorConflict, "USER_CANCELLED", "该账号已注销")
	}
	if user.Status != model.UserStatusEnabled {
		return model.UserLoginResult{}, model.NewError(model.ErrorForbidden, "USER_DISABLED", "该账号已被停用")
	}
	if u.issuer == nil || u.sessions == nil {
		return model.UserLoginResult{}, model.NewError(model.ErrorInternal, "AUTH_UNAVAILABLE", "登录服务暂不可用")
	}
	maxDevices := sharedmodel.DefaultAuthMaxDevices
	if u.authConfig != nil {
		setting, err := u.authConfig.GetSetting(ctx, target.ID)
		if err != nil {
			return model.UserLoginResult{}, err
		}
		maxDevices = setting.MaxDevices
	}
	input.MaxDevices = maxDevices
	return u.issueLoginSession(ctx, target, user, input)
}

// issueLoginSession 在单事务内落盘会话并按设备上限挤掉最早设备，随后签发 Access + Refresh 双 Token 并失效鉴权缓存。
func (u *UserUsecase) issueLoginSession(ctx context.Context, target model.ProductTarget, user model.User, input loginSessionIssueInput) (model.UserLoginResult, error) {
	sessionID := uuid.NewString()
	refreshToken, refreshHash, err := auth.GenerateRefreshToken(sessionID)
	if err != nil {
		return model.UserLoginResult{}, model.WrapError(model.ErrorInternal, "TOKEN_ISSUE_FAILED", "登录凭证签发失败", err)
	}
	refreshExpiresAt := time.Now().Add(u.tokenCfg.RefreshTTL)
	if err := u.sessions.CreateLoginSession(ctx, target.ID, model.CreateSessionInput{
		SessionID:        sessionID,
		UserID:           user.ID,
		DeviceCode:       input.DeviceCode,
		Os:               input.Os,
		IP:               input.IP,
		UserAgent:        input.UserAgent,
		LoginWay:         input.LoginWay,
		RefreshHash:      refreshHash,
		RefreshExpiresAt: refreshExpiresAt,
		MaxDevices:       input.MaxDevices,
	}); err != nil {
		return model.UserLoginResult{}, err
	}
	accessToken, accessExpiresAt, err := u.issuer.IssueUser(auth.UserTokenInput{
		UserID:     user.ID,
		ProductID:  target.ID,
		SessionID:  sessionID,
		TokenGen:   1,
		DeviceCode: input.DeviceCode,
		TTL:        u.tokenCfg.AccessTTL,
	})
	if err != nil {
		return model.UserLoginResult{}, model.WrapError(model.ErrorInternal, "TOKEN_ISSUE_FAILED", "登录凭证签发失败", err)
	}
	u.invalidateAuthStateCache(ctx, target.ID, user.ID)
	return model.UserLoginResult{
		Tokens: model.UserTokenPair{
			AccessToken:      accessToken,
			AccessExpiresAt:  accessExpiresAt,
			RefreshToken:     refreshToken,
			RefreshExpiresAt: refreshExpiresAt,
		},
		User: user,
	}, nil
}

// RefreshToken 校验刷新凭证与绑定设备码，在单事务内滚动轮换 Refresh Token 并签发新一代 Access Token（旧代宽限 10 分钟）。
func (u *UserUsecase) RefreshToken(ctx context.Context, target model.ProductTarget, input model.UserRefreshInput) (model.UserTokenPair, error) {
	deviceCode := strings.TrimSpace(input.DeviceCode)
	if deviceCode == "" {
		return model.UserTokenPair{}, model.NewError(model.ErrorInvalid, "DEVICE_CODE_REQUIRED", "请求头缺少设备标识 X-Device-Code")
	}
	if u.issuer == nil || u.sessions == nil {
		return model.UserTokenPair{}, model.NewError(model.ErrorInternal, "AUTH_UNAVAILABLE", "刷新服务暂不可用")
	}
	sessionID, presentedHash, ok := auth.ParseRefreshToken(input.RefreshToken)
	if !ok {
		return model.UserTokenPair{}, model.NewError(model.ErrorUnauthorized, "REFRESH_TOKEN_INVALID", "刷新凭证格式无效")
	}
	newRefreshToken, newRefreshHash, err := auth.GenerateRefreshToken(sessionID)
	if err != nil {
		return model.UserTokenPair{}, model.WrapError(model.ErrorInternal, "TOKEN_ISSUE_FAILED", "刷新凭证签发失败", err)
	}
	now := time.Now()
	res, err := u.sessions.RefreshSession(ctx, target.ID, model.RefreshSessionInput{
		SessionID:      sessionID,
		DeviceCode:     deviceCode,
		PresentedHash:  presentedHash,
		NewRefreshHash: newRefreshHash,
		RefreshTTL:     u.tokenCfg.RefreshTTL,
		RefreshGrace:   u.tokenCfg.RefreshGrace,
		SessionMaxLife: u.tokenCfg.SessionMaxLifetime,
		Now:            now,
	})
	if err != nil {
		if res.UserID > 0 {
			u.invalidateAuthStateCache(ctx, target.ID, res.UserID)
		}
		return model.UserTokenPair{}, err
	}
	accessToken, accessExpiresAt, err := u.issuer.IssueUser(auth.UserTokenInput{
		UserID:     res.UserID,
		ProductID:  target.ID,
		SessionID:  sessionID,
		TokenGen:   res.Gen,
		DeviceCode: deviceCode,
		TTL:        u.tokenCfg.AccessTTL,
	})
	if err != nil {
		return model.UserTokenPair{}, model.WrapError(model.ErrorInternal, "TOKEN_ISSUE_FAILED", "访问凭证签发失败", err)
	}
	u.invalidateAuthStateCache(ctx, target.ID, res.UserID)
	return model.UserTokenPair{
		AccessToken:      accessToken,
		AccessExpiresAt:  accessExpiresAt,
		RefreshToken:     newRefreshToken,
		RefreshExpiresAt: res.RefreshExpiresAt,
	}, nil
}

// Logout 吊销当前设备会话并失效鉴权状态缓存。
func (u *UserUsecase) Logout(ctx context.Context, target model.ProductTarget, userID int, sessionID string) error {
	if u.sessions == nil || sessionID == "" {
		return nil
	}
	if err := u.sessions.RevokeSession(ctx, target.ID, userID, sessionID, sharedmodel.SessionRevokeReasonLogout); err != nil {
		return err
	}
	u.invalidateAuthStateCache(ctx, target.ID, userID)
	return nil
}
