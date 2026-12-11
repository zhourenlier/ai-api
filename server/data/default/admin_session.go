package data

import (
	"context"
	"project.com/data/default/ent"
	"project.com/data/default/ent/admin"
	"project.com/data/default/ent/adminsession"
	"time"
)

type AdminSessionProvider struct{ data *Data }

// NewAdminSessionProvider 创建管理员会话表的数据访问 Provider。
func NewAdminSessionProvider(data *Data) *AdminSessionProvider {
	return &AdminSessionProvider{data: data}
}

// Create 保存已认证管理员会话及其受控过期时间。
func (p *AdminSessionProvider) Create(ctx context.Context, adminID int, jti, ip, userAgent string, expiresAt time.Time) error {
	return p.data.client.AdminSession.Create().SetAdminID(adminID).SetJti(jti).SetIP(ip).SetUserAgent(userAgent).SetExpiresAt(expiresAt).Exec(ctx)
}

// Get 校验指定管理员的会话标识仍然存在且有效。
func (p *AdminSessionProvider) Get(ctx context.Context, jti string, adminID int) (*ent.AdminSession, error) {
	return p.data.client.AdminSession.Query().Where(adminsession.JtiEQ(jti), adminsession.RevokedAtIsNil(), adminsession.ExpiresAtGT(time.Now()), adminsession.HasAdminWith(admin.IDEQ(adminID))).Only(ctx)
}

// Revoke 撤销指定会话，使其后续认证失败。
func (p *AdminSessionProvider) Revoke(ctx context.Context, jti string) error {
	return p.data.client.AdminSession.Update().Where(adminsession.JtiEQ(jti)).SetRevokedAt(time.Now()).Exec(ctx)
}
