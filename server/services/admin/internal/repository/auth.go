package repository

import (
	"context"
	"time"

	data "project.com/data/default"
	"project.com/services/admin/model"
)

type AuthRepository interface {
	FindAdminByUsername(context.Context, string) (*model.Admin, error)
	GetAdmin(context.Context, int) (*model.Admin, error)
	CreateSession(context.Context, int, string, string, string, time.Time) error
	ValidateSession(context.Context, string, int) error
	RevokeSession(context.Context, string) error
	UpdatePassword(context.Context, int, string) error
	UpdateTOTP(context.Context, int, string, bool) error
}

type authRepository struct {
	admins   *data.AdminProvider
	sessions *data.AdminSessionProvider
}

// NewAuthRepository 创建认证模块的持久化无关仓储。
func NewAuthRepository(admins *data.AdminProvider, sessions *data.AdminSessionProvider) AuthRepository {
	return &authRepository{admins: admins, sessions: sessions}
}

// FindAdminByUsername 查询认证所需管理员及权限。
func (r *authRepository) FindAdminByUsername(ctx context.Context, username string) (*model.Admin, error) {
	item, err := r.admins.FindByUsername(ctx, username)
	if err != nil {
		return nil, mapReadError(err)
	}
	return adminModel(item), nil
}

// GetAdmin 查询认证所需管理员及权限。
func (r *authRepository) GetAdmin(ctx context.Context, id int) (*model.Admin, error) {
	item, err := r.admins.Get(ctx, id)
	if err != nil {
		return nil, mapReadError(err)
	}
	return adminModel(item), nil
}

// CreateSession 创建可验证的管理员会话。
func (r *authRepository) CreateSession(ctx context.Context, adminID int, jti, ip, userAgent string, expiresAt time.Time) error {
	return mapWriteError(r.sessions.Create(ctx, adminID, jti, ip, userAgent, expiresAt), "SESSION_CONFLICT", "会话创建冲突")
}

// ValidateSession 验证会话仍存在、未撤销且未过期。
func (r *authRepository) ValidateSession(ctx context.Context, jti string, adminID int) error {
	_, err := r.sessions.Get(ctx, jti, adminID)
	return mapReadError(err)
}

// RevokeSession 撤销当前会话。
func (r *authRepository) RevokeSession(ctx context.Context, jti string) error {
	return mapMutationError(r.sessions.Revoke(ctx, jti))
}

// UpdatePassword 持久化管理员新密码哈希、记录改密时间并递增令牌版本。
func (r *authRepository) UpdatePassword(ctx context.Context, adminID int, hash string) error {
	return mapMutationError(r.admins.ResetPassword(ctx, adminID, hash))
}

// UpdateTOTP 持久化管理员加密后的 TOTP 密钥与启用开关。
func (r *authRepository) UpdateTOTP(ctx context.Context, adminID int, secretEnc string, enabled bool) error {
	return mapMutationError(r.admins.UpdateTOTP(ctx, adminID, secretEnc, enabled))
}
