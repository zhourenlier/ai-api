package biz

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"project.com/conf"
	"project.com/pkg/auth"
	"project.com/pkg/redisx"
	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

type AuthUsecase struct {
	config   *conf.Configs
	tokens   *auth.Verifier
	auth     repository.AuthRepository
	audit    repository.AuditLogRepository
	security *redisx.AdminSecurityStore
	logger   *slog.Logger
}

// NewAuthUsecase 创建带 IP 白名单、失败锁定与 TOTP 两步验证能力的管理员认证与授权业务用例。
func NewAuthUsecase(
	config *conf.Configs,
	tokens *auth.Verifier,
	authRepository repository.AuthRepository,
	audit repository.AuditLogRepository,
	security *redisx.AdminSecurityStore,
	logger *slog.Logger,
) *AuthUsecase {
	return &AuthUsecase{config: config, tokens: tokens, auth: authRepository, audit: audit, security: security, logger: logger}
}

// Login 按顺序校验全局 IP 白名单、登录失败锁定、账号密码与可选 TOTP，返回正式令牌或两步登录 Challenge。
func (u *AuthUsecase) Login(ctx context.Context, username, password, totpCode string, meta RequestMeta) (model.LoginResult, error) {
	if !u.config.AdminSecurity.IsAdminIPAllowed(meta.IP) {
		u.recordLogin(ctx, model.LoginLogInput{Username: username, Event: "login", Result: "failure", Reason: "ip_forbidden", RequestID: meta.RequestID, IP: meta.IP, UserAgent: meta.UserAgent})
		return model.LoginResult{}, model.NewError(model.ErrorForbidden, "ADMIN_IP_FORBIDDEN", "当前 IP 不在管理后台白名单内")
	}
	if u.config.AdminSecurity.Lockout.IsEnabled() && u.security != nil {
		if locked, remainSec := u.security.IsLoginLocked(ctx, username); locked {
			remainMin := int(math.Ceil(float64(remainSec) / 60.0))
			if remainMin < 1 {
				remainMin = 1
			}
			u.recordLogin(ctx, model.LoginLogInput{Username: username, Event: "login", Result: "failure", Reason: "account_locked", RequestID: meta.RequestID, IP: meta.IP, UserAgent: meta.UserAgent})
			return model.LoginResult{}, model.NewError(model.ErrorForbidden, "ACCOUNT_LOCKED", fmt.Sprintf("连续登录失败次数过多，账号已锁定，请 %d 分钟后再试或联系管理员解锁", remainMin))
		}
	}
	account, err := u.auth.FindAdminByUsername(ctx, username)
	if err != nil {
		if typed, ok := model.AsError(err); !ok || typed.Kind != model.ErrorNotFound {
			return model.LoginResult{}, err
		}
		return model.LoginResult{}, u.handleFailedAttempt(ctx, username, "invalid_credentials", meta)
	}
	if account.DeletedAt != nil || account.Status != model.StatusEnabled || bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(password)) != nil {
		return model.LoginResult{}, u.handleFailedAttempt(ctx, username, "invalid_credentials", meta)
	}
	if account.TOTPEnabled {
		if strings.TrimSpace(totpCode) == "" {
			return u.startTOTPChallenge(ctx, account)
		}
		if err = u.verifyAccountTOTP(ctx, account, totpCode); err != nil {
			u.handleFailedAttempt(ctx, account.Username, "invalid_totp", meta)
			return model.LoginResult{}, err
		}
	}
	return u.issueAdminSession(ctx, account, meta)
}

// startTOTPChallenge 为已开启 2FA 的账号签发 5 分钟一次性 Challenge 票据，引导前端进入第二步验证码校验。
func (u *AuthUsecase) startTOTPChallenge(ctx context.Context, account *model.Admin) (model.LoginResult, error) {
	if u.security == nil {
		return model.LoginResult{}, model.NewError(model.ErrorUnavailable, "SECURITY_STORE_UNAVAILABLE", "安全验证服务暂不可用")
	}
	token, err := newID()
	if err != nil {
		return model.LoginResult{}, model.WrapError(model.ErrorInternal, "SESSION_ID_FAILED", "服务暂时不可用", err)
	}
	if err = u.security.SaveTOTPChallenge(ctx, token, account.ID, totpChallengeTTL); err != nil {
		return model.LoginResult{}, model.WrapError(model.ErrorUnavailable, "SECURITY_STORE_UNAVAILABLE", "安全验证服务暂不可用", err)
	}
	return model.LoginResult{RequiresTOTP: true, ChallengeToken: token}, nil
}

// issueAdminSession 创建持久化会话、签发管理员 JWT、清空登录失败计数并写入成功登录审计。
func (u *AuthUsecase) issueAdminSession(ctx context.Context, account *model.Admin, meta RequestMeta) (model.LoginResult, error) {
	principal := u.principalFromAdmin(account)
	jti, err := newID()
	if err != nil {
		return model.LoginResult{}, model.WrapError(model.ErrorInternal, "SESSION_ID_FAILED", "服务暂时不可用", err)
	}
	expiresAt := time.Now().Add(u.config.JwtAuth.ExpireTimeout)
	if err = u.auth.CreateSession(ctx, account.ID, jti, meta.IP, meta.UserAgent, expiresAt); err != nil {
		return model.LoginResult{}, err
	}
	token, err := u.tokens.IssueAdmin(account.ID, jti, account.TokenVersion)
	if err != nil {
		_ = u.auth.RevokeSession(ctx, jti)
		return model.LoginResult{}, model.WrapError(model.ErrorInternal, "TOKEN_ISSUE_FAILED", "服务暂时不可用", err)
	}
	if u.security != nil {
		u.security.ClearLoginFailures(ctx, account.Username)
	}
	adminID := account.ID
	u.recordLogin(ctx, model.LoginLogInput{AdminID: &adminID, Username: account.Username, Event: "login", Result: "success", RequestID: meta.RequestID, IP: meta.IP, UserAgent: meta.UserAgent})
	return model.LoginResult{AccessToken: token, Admin: principal}, nil
}

// Logout 撤销当前已认证会话；登录日志失败不得伪造登出失败。
func (u *AuthUsecase) Logout(ctx context.Context, principal Principal, meta RequestMeta) error {
	if err := u.auth.RevokeSession(ctx, principal.SessionID); err != nil {
		return err
	}
	adminID := principal.AdminID
	u.recordLogin(ctx, model.LoginLogInput{AdminID: &adminID, Username: principal.Username, Event: "logout", Result: "success", RequestID: meta.RequestID, IP: meta.IP, UserAgent: meta.UserAgent})
	return nil
}

// Authenticate 验证 Bearer JWT、令牌版本与会话，失败统一返回未认证错误。
func (u *AuthUsecase) Authenticate(ctx context.Context, token string) (Principal, error) {
	claims, err := u.tokens.ParseAdmin(token)
	if err != nil {
		return Principal{}, unauthorized()
	}
	id, err := strconv.Atoi(claims.Subject)
	if err != nil {
		return Principal{}, unauthorized()
	}
	account, err := u.auth.GetAdmin(ctx, id)
	if err != nil || account.Status != model.StatusEnabled || account.TokenVersion != claims.TokenVersion {
		return Principal{}, unauthorized()
	}
	if err = u.auth.ValidateSession(ctx, claims.SessionID, id); err != nil {
		return Principal{}, unauthorized()
	}
	principal := u.principalFromAdmin(account)
	principal.SessionID = claims.SessionID
	return principal, nil
}

// Authorize 仅校验已认证主体的权限集合，不重复执行登录认证。
func (u *AuthUsecase) Authorize(principal Principal, permission string) error {
	if !principal.Has(permission) {
		return model.NewError(model.ErrorForbidden, "FORBIDDEN", "没有执行该操作的权限")
	}
	return nil
}

// handleFailedAttempt 记录登录失败审计、累加失败锁定计数并在触发锁定时返回锁定提示。
func (u *AuthUsecase) handleFailedAttempt(ctx context.Context, username, reason string, meta RequestMeta) error {
	u.recordLogin(ctx, model.LoginLogInput{Username: username, Event: "login", Result: "failure", Reason: reason, RequestID: meta.RequestID, IP: meta.IP, UserAgent: meta.UserAgent})
	lockCfg := u.config.AdminSecurity.Lockout
	if lockCfg.IsEnabled() && u.security != nil && strings.TrimSpace(username) != "" {
		if locked, _ := u.security.RecordLoginFailure(ctx, username, lockCfg.MaxFailures, lockCfg.Window, lockCfg.LockDuration); locked {
			lockMin := int(math.Ceil(lockCfg.LockDuration.Minutes()))
			if lockMin < 1 {
				lockMin = 1
			}
			return model.NewError(model.ErrorForbidden, "ACCOUNT_LOCKED", fmt.Sprintf("连续登录失败次数过多，账号已锁定 %d 分钟", lockMin))
		}
	}
	return model.NewError(model.ErrorUnauthenticated, "INVALID_CREDENTIALS", "用户名或密码错误")
}

// recordLogin 持久化登录审计，失败仅记录结构化错误而不改写认证结果。
func (u *AuthUsecase) recordLogin(ctx context.Context, input model.LoginLogInput) {
	if err := u.audit.CreateLogin(ctx, input); err != nil {
		u.logger.Error("admin login audit persistence failed", "request_id", input.RequestID, "username", input.Username, "event", input.Event, "result", input.Result, "error", err)
	}
}

// unauthorized 返回不泄露认证失败细节的领域错误。
func unauthorized() error {
	return model.NewError(model.ErrorUnauthenticated, "UNAUTHORIZED", "登录已失效")
}

// principalFromAdmin 从领域管理员、权限、产品数据范围（多组并集）与密码策略状态构造认证主体。
func (u *AuthUsecase) principalFromAdmin(account *model.Admin) Principal {
	permissions := make(map[string]struct{})
	allProducts := account.IsRoot
	allowedProducts := make(map[int]struct{})
	for _, group := range account.Groups {
		for _, code := range group.PermissionCodes {
			permissions[code] = struct{}{}
		}
		if group.IsRoot || group.AllProducts {
			allProducts = true
		} else {
			for _, pid := range group.ProductIDs {
				allowedProducts[pid] = struct{}{}
			}
		}
	}
	if allProducts {
		allowedProducts = nil
	}
	maxAge := 0
	if u.config != nil {
		maxAge = u.config.AdminSecurity.Password.MaxAgeDays
	}
	ageDays, expired := computePasswordAge(account.PasswordChangedAt, account.CreatedAt, maxAge, time.Now())
	return Principal{
		AdminID:            account.ID,
		Username:           account.Username,
		DisplayName:        account.DisplayName,
		TOTPEnabled:        account.TOTPEnabled,
		PasswordExpired:    expired,
		PasswordAgeDays:    ageDays,
		PasswordMaxAgeDays: maxAge,
		Permissions:        permissions,
		AllProducts:        allProducts,
		AllowedProductIDs:  allowedProducts,
	}
}

// newID 生成不可预测的会话或 Challenge 标识。
func newID() (string, error) {
	bytes := make([]byte, 24)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
