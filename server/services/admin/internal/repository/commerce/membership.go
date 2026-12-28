package commerce

import (
	"context"
	"errors"
	"time"

	productdata "project.com/data/product"
	productent "project.com/data/product/ent"
	membershipdata "project.com/data/product/membership"
	sharedmodel "project.com/model"
	"project.com/services/admin/model"
)

// MembershipRepository 定义管理端查看用户会员状态、管理员手动授权与撤销回收的仓储接口。
type MembershipRepository interface {
	GetUserMembership(ctx context.Context, productID, userID int, now time.Time) (model.UserMembership, error)
	ListGrants(ctx context.Context, productID int, filter model.MembershipGrantListFilter, page model.Page) ([]model.MembershipGrant, int, error)
	GrantByAdmin(ctx context.Context, productID int, input model.MembershipGrantCreateInput, now time.Time) (model.MembershipGrant, model.UserMembership, error)
	RevokeGrant(ctx context.Context, productID, grantID, operatorAdminID int, remark string, now time.Time) (int, model.UserMembership, error)
}

type membershipRepository struct {
	manager *productdata.ProductDBManager
}

// NewMembershipRepository 创建经 ProductDBManager 路由的多产品会员仓储实现。
func NewMembershipRepository(manager *productdata.ProductDBManager) MembershipRepository {
	return &membershipRepository{manager: manager}
}

// GetUserMembership 查询指定用户在目标产品下的实时会员状态，若高版本自然到期则惰性重算切回剩余低版本。
func (r *membershipRepository) GetUserMembership(ctx context.Context, productID, userID int, now time.Time) (model.UserMembership, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.UserMembership{}, err
	}
	row, err := db.UserMemberships().GetByUserID(ctx, userID)
	if err != nil {
		if productent.IsNotFound(err) {
			return model.UserMembership{
				UserID:   userID,
				IsMember: false,
				Status:   sharedmodel.MembershipStatusNormal,
				Version:  sharedmodel.MembershipVersionNone,
				Level:    0,
			}, nil
		}
		return model.UserMembership{}, mapMembershipError(err)
	}
	if needsLazyVersionDowngrade(row, now) {
		var refreshed *productent.UserMembership
		if txErr := db.WithTx(ctx, func(tx *productdata.ProductData) error {
			var recalcErr error
			refreshed, recalcErr = tx.UserMemberships().RecalculateFromGrants(ctx, tx.MembershipGrants(), userID, now)
			return recalcErr
		}); txErr == nil && refreshed != nil {
			row = refreshed
		}
	}
	return toAdminUserMembershipModel(row, now), nil
}

// ListGrants 按用户、来源类型、状态与订单号分页查询会员授权账本列表。
func (r *membershipRepository) ListGrants(ctx context.Context, productID int, filter model.MembershipGrantListFilter, page model.Page) ([]model.MembershipGrant, int, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := db.MembershipGrants().List(ctx, membershipdata.GrantListFilter{
		UserID:     filter.UserID,
		SourceType: filter.SourceType,
		Status:     filter.Status,
		OrderNo:    filter.OrderNo,
		Offset:     page.Offset(),
		Limit:      page.PageSize,
	})
	if err != nil {
		return nil, 0, mapMembershipError(err)
	}
	items := make([]model.MembershipGrant, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAdminMembershipGrantModel(row))
	}
	return items, total, nil
}

// GrantByAdmin 在单一事务内为指定用户写入管理员手动授权记录，并基于全部有效账本重算更新用户会员表。
func (r *membershipRepository) GrantByAdmin(ctx context.Context, productID int, input model.MembershipGrantCreateInput, now time.Time) (model.MembershipGrant, model.UserMembership, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.MembershipGrant{}, model.UserMembership{}, err
	}
	if _, err := db.Users().GetByID(ctx, input.UserID); err != nil {
		if productent.IsNotFound(err) {
			return model.MembershipGrant{}, model.UserMembership{}, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "目标用户不存在")
		}
		return model.MembershipGrant{}, model.UserMembership{}, mapMembershipError(err)
	}
	secs, isLifetime, err := sharedmodel.DurationToGrantedSeconds(input.DurationUnit, input.DurationValue, now)
	if err != nil {
		return model.MembershipGrant{}, model.UserMembership{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", err.Error())
	}
	var endAt *time.Time
	if !isLifetime {
		t := now.Add(time.Duration(secs) * time.Second)
		endAt = &t
	}
	var grantOut model.MembershipGrant
	var memberOut model.UserMembership
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		created, createErr := tx.MembershipGrants().Create(ctx, membershipdata.GrantCreateInput{
			UserID:          input.UserID,
			SourceType:      sharedmodel.MembershipGrantSourceAdmin,
			OrderNo:         "",
			PlanID:          0,
			OperatorAdminID: input.OperatorAdminID,
			Version:         input.Version,
			IsLifetime:      isLifetime,
			DurationUnit:    input.DurationUnit,
			DurationValue:   input.DurationValue,
			GrantedSeconds:  secs,
			StartAt:         now,
			EndAt:           endAt,
			Remark:          input.Remark,
		})
		if createErr != nil {
			return mapMembershipError(createErr)
		}
		updatedMember, recalcErr := tx.UserMemberships().RecalculateFromGrants(ctx, tx.MembershipGrants(), input.UserID, now)
		if recalcErr != nil {
			return mapMembershipError(recalcErr)
		}
		grantOut = toAdminMembershipGrantModel(created)
		memberOut = toAdminUserMembershipModel(updatedMember, now)
		return nil
	})
	return grantOut, memberOut, err
}

// RevokeGrant 在单一事务内撤销指定有效授权记录，并重算回退目标用户的会员版本、永久/定期状态与到期时间。
func (r *membershipRepository) RevokeGrant(ctx context.Context, productID, grantID, operatorAdminID int, remark string, now time.Time) (int, model.UserMembership, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return 0, model.UserMembership{}, err
	}
	var targetUserID int
	var memberOut model.UserMembership
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		row, getErr := tx.MembershipGrants().GetByID(ctx, grantID)
		if getErr != nil {
			return mapMembershipError(getErr)
		}
		if row.Status != sharedmodel.MembershipGrantStatusActive {
			return model.NewError(model.ErrorConflict, "MEMBERSHIP_GRANT_ALREADY_REVOKED", "该授权记录已回收，请勿重复操作")
		}
		targetUserID = row.UserID
		affected, revErr := tx.MembershipGrants().RevokeByID(ctx, grantID, operatorAdminID, remark, now)
		if revErr != nil {
			return mapMembershipError(revErr)
		}
		if affected == 0 {
			return model.NewError(model.ErrorConflict, "MEMBERSHIP_GRANT_ALREADY_REVOKED", "该授权记录已回收")
		}
		updatedMember, recalcErr := tx.UserMemberships().RecalculateFromGrants(ctx, tx.MembershipGrants(), row.UserID, now)
		if recalcErr != nil {
			return mapMembershipError(recalcErr)
		}
		memberOut = toAdminUserMembershipModel(updatedMember, now)
		return nil
	})
	return targetUserID, memberOut, err
}

// needsLazyVersionDowngrade 判断定期会员是否满足高版本刚自然到期、低版本仍有效需触发惰性降级刷新条件。
func needsLazyVersionDowngrade(row *productent.UserMembership, now time.Time) bool {
	if row == nil || row.Status != sharedmodel.MembershipStatusNormal {
		return false
	}
	if row.ExpireAt == nil || !row.ExpireAt.After(now) {
		return false
	}
	return row.VersionExpireAt != nil && !row.VersionExpireAt.After(now)
}

// toAdminUserMembershipModel 将 Ent 用户会员记录映射为管理端领域对象，并按双态规则计算当前实时生效态。
func toAdminUserMembershipModel(row *productent.UserMembership, now time.Time) model.UserMembership {
	isMember := sharedmodel.IsActiveMembership(row.Status, row.ExpireAt, now)
	effectiveVersion := row.Version
	if !isMember {
		effectiveVersion = sharedmodel.MembershipVersionNone
	}
	updatedAt := row.UpdatedAt
	return model.UserMembership{
		UserID:          row.UserID,
		IsMember:        isMember,
		Status:          row.Status,
		Version:         effectiveVersion,
		Level:           row.Level,
		StartedAt:       row.StartedAt,
		VersionExpireAt: row.VersionExpireAt,
		ExpireAt:        row.ExpireAt,
		UpdatedAt:       &updatedAt,
	}
}

// toAdminMembershipGrantModel 将 Ent 会员授权记录映射为管理端领域对象。
func toAdminMembershipGrantModel(row *productent.MembershipGrant) model.MembershipGrant {
	return model.MembershipGrant{
		ID:              row.ID,
		UserID:          row.UserID,
		SourceType:      row.SourceType,
		OrderNo:         row.OrderNo,
		PlanID:          row.PlanID,
		OperatorAdminID: row.OperatorAdminID,
		Version:         row.Version,
		IsLifetime:      row.IsLifetime,
		DurationUnit:    row.DurationUnit,
		DurationValue:   row.DurationValue,
		GrantedSeconds:  row.GrantedSeconds,
		StartAt:         row.StartAt,
		EndAt:           row.EndAt,
		Status:          row.Status,
		RevokedAt:       row.RevokedAt,
		Remark:          row.Remark,
		CreatedAt:       row.CreatedAt,
	}
}

// mapMembershipError 将产品子库会员操作异常映射为稳定的管理端领域错误码。
func mapMembershipError(err error) error {
	if err == nil {
		return nil
	}
	var domainErr *model.Error
	if errors.As(err, &domainErr) {
		return err
	}
	if productent.IsNotFound(err) {
		return model.NewError(model.ErrorNotFound, "MEMBERSHIP_GRANT_NOT_FOUND", "会员授权记录不存在")
	}
	return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
}
