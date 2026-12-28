package repository

import (
	"context"
	"time"

	productdata "project.com/data/product"
	productent "project.com/data/product/ent"
	membershipdata "project.com/data/product/membership"
	sharedmodel "project.com/model"
	"project.com/services/api/model"
)

// MembershipRepository 定义用户端查询个人实时会员状态（含跨版本到期惰性降级）与授权记录的仓储接口。
type MembershipRepository interface {
	GetOrRefreshByUserID(ctx context.Context, productID, userID int, now time.Time) (model.ClientMembershipSummary, bool, error)
	ListMyGrants(ctx context.Context, productID, userID, offset, limit int) ([]model.ClientMembershipGrant, int, error)
}

type membershipRepository struct {
	manager *productdata.ProductDBManager
}

// NewMembershipRepository 创建经 ProductDBManager 路由的用户端会员仓储实现。
func NewMembershipRepository(manager *productdata.ProductDBManager) MembershipRepository {
	return &membershipRepository{manager: manager}
}

// GetOrRefreshByUserID 查询用户实时会员状态；当检测到高版本刚自然到期但仍有剩余低版本时，自动在事务内重算并更新。
func (r *membershipRepository) GetOrRefreshByUserID(ctx context.Context, productID, userID int, now time.Time) (model.ClientMembershipSummary, bool, error) {
	db, err := openClientProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.ClientMembershipSummary{}, false, err
	}
	row, err := db.UserMemberships().GetByUserID(ctx, userID)
	if err != nil {
		if productent.IsNotFound(err) {
			return model.ClientMembershipSummary{
				IsMember: false,
				Status:   sharedmodel.MembershipStatusNormal,
				Version:  sharedmodel.MembershipVersionNone,
				Level:    0,
			}, false, nil
		}
		return model.ClientMembershipSummary{}, false, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
	downgraded := false
	if row.Status == sharedmodel.MembershipStatusNormal && row.ExpireAt != nil && row.ExpireAt.After(now) && row.VersionExpireAt != nil && !row.VersionExpireAt.After(now) {
		var refreshed *productent.UserMembership
		if txErr := db.WithTx(ctx, func(tx *productdata.ProductData) error {
			var upErr error
			refreshed, upErr = tx.UserMemberships().RecalculateFromGrants(ctx, tx.MembershipGrants(), userID, now)
			return upErr
		}); txErr == nil && refreshed != nil {
			row = refreshed
			downgraded = true
		}
	}
	isMember := sharedmodel.IsActiveMembership(row.Status, row.ExpireAt, now)
	effectiveVersion := row.Version
	if !isMember {
		effectiveVersion = sharedmodel.MembershipVersionNone
	}
	return model.ClientMembershipSummary{
		IsMember:        isMember,
		Status:          row.Status,
		Version:         effectiveVersion,
		Level:           row.Level,
		StartedAt:       row.StartedAt,
		VersionExpireAt: row.VersionExpireAt,
		ExpireAt:        row.ExpireAt,
	}, downgraded, nil
}

// ListMyGrants 分页查询当前登录用户的个人会员版本授权记录。
func (r *membershipRepository) ListMyGrants(ctx context.Context, productID, userID, offset, limit int) ([]model.ClientMembershipGrant, int, error) {
	db, err := openClientProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := db.MembershipGrants().List(ctx, membershipdata.GrantListFilter{
		UserID: &userID,
		Offset: offset,
		Limit:  limit,
	})
	if err != nil {
		return nil, 0, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
	items := make([]model.ClientMembershipGrant, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.ClientMembershipGrant{
			ID:            row.ID,
			SourceType:    row.SourceType,
			OrderNo:       row.OrderNo,
			PlanID:        row.PlanID,
			Version:       row.Version,
			IsLifetime:    row.IsLifetime,
			DurationUnit:  row.DurationUnit,
			DurationValue: row.DurationValue,
			StartAt:       row.StartAt,
			EndAt:         row.EndAt,
			Status:        row.Status,
			RevokedAt:     row.RevokedAt,
			CreatedAt:     row.CreatedAt,
		})
	}
	return items, total, nil
}
