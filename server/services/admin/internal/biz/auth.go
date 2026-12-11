package biz

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"strconv"
	"time"

	"golang.org/x/crypto/bcrypt"
	"project.com/conf"
	"project.com/pkg/auth"
	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

type AuthUsecase struct {
	config *conf.Configs
	tokens *auth.Verifier
	auth   repository.AuthRepository
	audit  repository.AuditLogRepository
	logger *slog.Logger
}

// NewAuthUsecase 创建管理员认证与授权业务用例。
func NewAuthUsecase(config *conf.Configs, tokens *auth.Verifier, authRepository repository.AuthRepository, audit repository.AuditLogRepository, logger *slog.Logger) *AuthUsecase {
	return &AuthUsecase{config: config, tokens: tokens, auth: authRepository, audit: audit, logger: logger}
}

// Login 验证账号密码、创建会话并记录成功或失败登录日志。
func (u *AuthUsecase) Login(ctx context.Context, username, password string, meta RequestMeta) (string, Principal, error) {
	account, err := u.auth.FindAdminByUsername(ctx, username)
	if err != nil {
		if typed, ok := model.AsError(err); !ok || typed.Kind != model.ErrorNotFound {
			return "", Principal{}, err
		}
		return "", Principal{}, u.invalidCredentials(ctx, username, meta)
	}
	if account.DeletedAt != nil || account.Status != model.StatusEnabled || bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(password)) != nil {
		return "", Principal{}, u.invalidCredentials(ctx, username, meta)
	}
	principal := principalFromAdmin(account)
	jti, err := newID()
	if err != nil {
		return "", Principal{}, model.WrapError(model.ErrorInternal, "SESSION_ID_FAILED", "服务暂时不可用", err)
	}
	expiresAt := time.Now().Add(u.config.JwtAuth.ExpireTimeout)
	if err = u.auth.CreateSession(ctx, account.ID, jti, meta.IP, meta.UserAgent, expiresAt); err != nil {
		return "", Principal{}, err
	}
	token, err := u.tokens.IssueAdmin(account.ID, jti, account.TokenVersion)
	if err != nil {
		_ = u.auth.RevokeSession(ctx, jti)
		return "", Principal{}, model.WrapError(model.ErrorInternal, "TOKEN_ISSUE_FAILED", "服务暂时不可用", err)
	}
	adminID := account.ID
	u.recordLogin(ctx, model.LoginLogInput{AdminID: &adminID, Username: account.Username, Event: "login", Result: "success", RequestID: meta.RequestID, IP: meta.IP, UserAgent: meta.UserAgent})
	return token, principal, nil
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
	principal := principalFromAdmin(account)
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

// invalidCredentials 记录脱敏的登录失败，并返回统一认证错误。
func (u *AuthUsecase) invalidCredentials(ctx context.Context, username string, meta RequestMeta) error {
	u.recordLogin(ctx, model.LoginLogInput{Username: username, Event: "login", Result: "failure", Reason: "invalid_credentials", RequestID: meta.RequestID, IP: meta.IP, UserAgent: meta.UserAgent})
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

// principalFromAdmin 从领域管理员和权限构造认证主体。
func principalFromAdmin(account *model.Admin) Principal {
	permissions := make(map[string]struct{})
	for _, group := range account.Groups {
		for _, code := range group.PermissionCodes {
			permissions[code] = struct{}{}
		}
	}
	return Principal{AdminID: account.ID, Username: account.Username, DisplayName: account.DisplayName, Permissions: permissions}
}

// newID 生成不可预测的会话标识。
func newID() (string, error) {
	bytes := make([]byte, 24)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
