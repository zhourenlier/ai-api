// Package membership 封装单个产品子库中用户会员状态与版本授权账本的数据访问能力。
package membership

import (
	"context"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/predicate"
	"project.com/data/product/ent/usermembership"
	sharedmodel "project.com/model"
)

// UserMembershipProvider 封装 user_memberships 表的查询、批量映射与重算结果幂等写入能力。
type UserMembershipProvider struct {
	client *ent.Client
}

// NewUserMembershipProvider 基于产品子库 Ent 客户端构造用户会员状态 Provider。
func NewUserMembershipProvider(client *ent.Client) *UserMembershipProvider {
	return &UserMembershipProvider{client: client}
}

// GetByUserID 查询单个用户的会员状态记录，未开通时返回 ent.NotFoundError。
func (p *UserMembershipProvider) GetByUserID(ctx context.Context, userID int) (*ent.UserMembership, error) {
	return p.client.UserMembership.Query().
		Where(usermembership.UserIDEQ(userID)).
		Only(ctx)
}

// ListByUserIDs 批量按用户 ID 列表查询会员状态（供后台产品用户列表防 N+1 组装会员摘要）。
func (p *UserMembershipProvider) ListByUserIDs(ctx context.Context, userIDs []int) ([]*ent.UserMembership, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	return p.client.UserMembership.Query().
		Where(usermembership.UserIDIn(userIDs...)).
		All(ctx)
}

// UpsertComputedState 将重算后的会员双态（永久 status=1 或定期 status=0 + expire_at）与版本（1~4）幂等写入 user_memberships，不覆盖保留字段 level。
func (p *UserMembershipProvider) UpsertComputedState(ctx context.Context, userID int, state sharedmodel.ComputedMembershipState, now time.Time) (*ent.UserMembership, error) {
	existing, err := p.client.UserMembership.Query().
		Where(
			usermembership.UserIDEQ(userID),
			predicate.UserMembership(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
	if err != nil {
		if !ent.IsNotFound(err) {
			return nil, err
		}
		builder := p.client.UserMembership.Create().
			SetUserID(userID).
			SetStatus(state.Status).
			SetVersion(state.Version).
			SetLevel(0).
			SetCreatedAt(now).
			SetUpdatedAt(now)
		if state.StartedAt != nil {
			builder.SetStartedAt(*state.StartedAt)
		}
		if state.VersionExpireAt != nil {
			builder.SetVersionExpireAt(*state.VersionExpireAt)
		}
		if state.ExpireAt != nil {
			builder.SetExpireAt(*state.ExpireAt)
		}
		return builder.Save(ctx)
	}
	// 保留已有 level 字段（套餐授权不覆盖等级）以及后台手工禁用态（若已设为 status=2 则保留禁用态）。
	nextStatus := state.Status
	if existing.Status == sharedmodel.MembershipStatusDisabled {
		nextStatus = sharedmodel.MembershipStatusDisabled
	}
	upd := p.client.UserMembership.UpdateOneID(existing.ID).
		SetStatus(nextStatus).
		SetVersion(state.Version).
		SetUpdatedAt(now)
	if state.StartedAt != nil {
		upd.SetStartedAt(*state.StartedAt)
	} else {
		upd.ClearStartedAt()
	}
	if state.VersionExpireAt != nil {
		upd.SetVersionExpireAt(*state.VersionExpireAt)
	} else {
		upd.ClearVersionExpireAt()
	}
	if state.ExpireAt != nil {
		upd.SetExpireAt(*state.ExpireAt)
	} else {
		upd.ClearExpireAt()
	}
	return upd.Save(ctx)
}

// RecalculateFromGrants 在事务内拉取用户全部有效会员授权账本并重算写入 user_memberships（不覆盖保留字段 level）。
func (p *UserMembershipProvider) RecalculateFromGrants(
	ctx context.Context,
	grants *MembershipGrantProvider,
	userID int,
	now time.Time,
) (*ent.UserMembership, error) {
	rows, err := grants.ListActiveByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	snapshots := make([]sharedmodel.MembershipGrantSnapshot, 0, len(rows))
	for _, row := range rows {
		snapshots = append(snapshots, sharedmodel.MembershipGrantSnapshot{
			ID:             row.ID,
			Version:        row.Version,
			IsLifetime:     row.IsLifetime,
			GrantedSeconds: row.GrantedSeconds,
			CreatedAt:      row.CreatedAt,
		})
	}
	computed := sharedmodel.ComputeMembershipState(snapshots, now)
	return p.UpsertComputedState(ctx, userID, computed, now)
}
