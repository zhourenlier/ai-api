package product

import (
	"context"
	stdsql "database/sql"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/usersession"
)

// UserSessionProvider 封装单个产品子库 user_sessions 表的只读查询、鉴权状态拉取与分批清理能力。
type UserSessionProvider struct {
	client *ent.Client
	sqlDB  *stdsql.DB
}

// GetByID 按会话主键查询单条会话记录（用于失效原因诊断或刷新校验）。
func (p *UserSessionProvider) GetByID(ctx context.Context, sessionID string) (*ent.UserSession, error) {
	return p.client.UserSession.Get(ctx, sessionID)
}

// ListActiveByUser 查询指定用户当前所有未吊销且未过期的在线会话，供鉴权状态缓存回源使用。
func (p *UserSessionProvider) ListActiveByUser(ctx context.Context, userID int, now time.Time) ([]*ent.UserSession, error) {
	return p.client.UserSession.Query().
		Where(
			usersession.UserIDEQ(userID),
			usersession.RevokedAtIsNil(),
			usersession.RefreshExpiresAtGT(now),
		).
		Order(usersession.ByCreatedAt(sql.OrderAsc())).
		All(ctx)
}

// ListByUser 按用户 ID 分页查询会话/登录记录；activeOnly=true 时仅返回当前在线会话。
func (p *UserSessionProvider) ListByUser(ctx context.Context, userID int, activeOnly bool, offset, limit int) ([]*ent.UserSession, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	query := p.client.UserSession.Query().Where(usersession.UserIDEQ(userID))
	if activeOnly {
		query = query.Where(
			usersession.RevokedAtIsNil(),
			usersession.RefreshExpiresAtGT(time.Now()),
		)
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := query.
		Order(usersession.ByCreatedAt(sql.OrderDesc())).
		Offset(offset).
		Limit(limit).
		All(ctx)
	return items, total, err
}

// PurgeExpiredBefore 分批删除创建时间早于 cutoff 且已吊销或已过期的历史会话，绝不删除仍在线的会话。
func (p *UserSessionProvider) PurgeExpiredBefore(ctx context.Context, cutoff time.Time, batchSize int) (int64, error) {
	if p.sqlDB == nil {
		return 0, nil
	}
	if batchSize <= 0 {
		batchSize = 1000
	}
	const query = `
DELETE FROM user_sessions
WHERE id IN (
	SELECT id FROM user_sessions
	WHERE created_at < $1
	  AND (revoked_at IS NOT NULL OR refresh_expires_at <= $2)
	LIMIT $3
)`
	res, err := p.sqlDB.ExecContext(ctx, query, cutoff, time.Now(), batchSize)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
