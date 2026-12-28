package repository

import (
	"context"
	"errors"
	"time"

	productdata "project.com/data/product"
	coupondata "project.com/data/product/coupon"
	productent "project.com/data/product/ent"
	sharedmodel "project.com/model"
	"project.com/services/api/model"
)

// MyCouponsQuery 描述用户端分页查询“我的优惠券”的聚合入参。
type MyCouponsQuery struct {
	ProductID int
	UserID    int
	Status    *int
	Offset    int
	Limit     int
	Now       time.Time
}

// CouponRepository 定义用户端公开领券、口令兑券与我的优惠券分页查询仓储接口。
type CouponRepository interface {
	ListPublicClaimable(ctx context.Context, productID int, now time.Time) ([]model.ClientCoupon, error)
	ClaimByID(ctx context.Context, productID, couponID, userID int, now time.Time) (model.ClientUserCoupon, error)
	RedeemByCode(ctx context.Context, productID int, code string, userID int, now time.Time) (model.ClientUserCoupon, error)
	ListMyCoupons(ctx context.Context, query MyCouponsQuery) ([]model.ClientUserCoupon, int, error)
}

type couponRepository struct {
	manager *productdata.ProductDBManager
}

// NewCouponRepository 创建经 ProductDBManager 路由的用户端优惠券仓储实现。
func NewCouponRepository(manager *productdata.ProductDBManager) CouponRepository {
	return &couponRepository{manager: manager}
}

// ListPublicClaimable 查询当前时刻对 C 端公开可见且可领取的优惠券列表。
func (r *couponRepository) ListPublicClaimable(ctx context.Context, productID int, now time.Time) ([]model.ClientCoupon, error) {
	db, err := openClientProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, err
	}
	rows, err := db.Coupons().ListPublicClaimable(ctx, now)
	if err != nil {
		return nil, mapClientCouponError(err)
	}
	items := make([]model.ClientCoupon, 0, len(rows))
	for _, row := range rows {
		items = append(items, toClientCouponModel(row))
	}
	return items, nil
}

// ClaimByID 在单一事务内校验公开优惠券领取窗口、每人限领与总库存并为用户发放一张优惠券。
func (r *couponRepository) ClaimByID(ctx context.Context, productID, couponID, userID int, now time.Time) (model.ClientUserCoupon, error) {
	db, err := openClientProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.ClientUserCoupon{}, err
	}
	return claimCouponTx(ctx, db, func(tx *productdata.ProductData) (*productent.Coupon, error) {
		tpl, getErr := tx.Coupons().GetByIDForUpdate(ctx, couponID)
		if getErr != nil {
			return nil, getErr
		}
		if !tpl.IsPublic {
			return nil, model.NewError(model.ErrorForbidden, "COUPON_NOT_PUBLIC", "该优惠券需凭兑换码领取")
		}
		return tpl, nil
	}, userID, now)
}

// RedeemByCode 在单一事务内按兑换码（支持隐藏券）校验时效、限领与库存并为用户发放一张优惠券。
func (r *couponRepository) RedeemByCode(ctx context.Context, productID int, code string, userID int, now time.Time) (model.ClientUserCoupon, error) {
	db, err := openClientProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.ClientUserCoupon{}, err
	}
	return claimCouponTx(ctx, db, func(tx *productdata.ProductData) (*productent.Coupon, error) {
		return tx.Coupons().GetByCodeForUpdate(ctx, code)
	}, userID, now)
}

// ListMyCoupons 分页查询当前登录用户的“我的优惠券”列表并批量组装券规则信息（杜绝 N+1）。
func (r *couponRepository) ListMyCoupons(ctx context.Context, query MyCouponsQuery) ([]model.ClientUserCoupon, int, error) {
	db, err := openClientProductDB(ctx, r.manager, query.ProductID)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := db.UserCoupons().List(ctx, coupondata.UserCouponListFilter{
		UserID: &query.UserID,
		Status: query.Status,
		Offset: query.Offset,
		Limit:  query.Limit,
	})
	if err != nil {
		return nil, 0, mapClientCouponError(err)
	}
	ids := make([]int, 0, len(rows))
	seen := make(map[int]struct{}, len(rows))
	for _, row := range rows {
		if _, ok := seen[row.CouponID]; !ok {
			seen[row.CouponID] = struct{}{}
			ids = append(ids, row.CouponID)
		}
	}
	tplRows, err := db.Coupons().GetByIDs(ctx, ids)
	if err != nil {
		return nil, 0, mapClientCouponError(err)
	}
	tplMap := make(map[int]*productent.Coupon, len(tplRows))
	for _, tpl := range tplRows {
		tplMap[tpl.ID] = tpl
	}
	items := make([]model.ClientUserCoupon, 0, len(rows))
	for _, row := range rows {
		items = append(items, toClientUserCouponModel(row, tplMap[row.CouponID], query.Now))
	}
	return items, total, nil
}

// claimCouponTx 统一执行领券事务：校验启停/领取时间窗口/每人限领/固定有效期、行锁扣减库存并写入 user_coupons。
func claimCouponTx(
	ctx context.Context,
	db *productdata.ProductData,
	loader func(*productdata.ProductData) (*productent.Coupon, error),
	userID int,
	now time.Time,
) (model.ClientUserCoupon, error) {
	var out model.ClientUserCoupon
	err := db.WithTx(ctx, func(tx *productdata.ProductData) error {
		tpl, err := loader(tx)
		if err != nil {
			return mapClientCouponError(err)
		}
		if tpl.Status != sharedmodel.CouponStatusEnabled {
			return model.NewError(model.ErrorConflict, "COUPON_DISABLED", "该优惠券已停用，暂不可领取")
		}
		if tpl.ClaimStartAt != nil && now.Before(*tpl.ClaimStartAt) {
			return model.NewError(model.ErrorConflict, "COUPON_CLAIM_NOT_STARTED", "尚未到优惠券领取开始时间")
		}
		if tpl.ClaimEndAt != nil && now.After(*tpl.ClaimEndAt) {
			return model.NewError(model.ErrorConflict, "COUPON_CLAIM_ENDED", "优惠券领取时间已截止")
		}
		expireAt, err := sharedmodel.ResolveUserCouponExpireAt(now, tpl.ExpireType, tpl.ExpireDays, tpl.ExpireAt)
		if err != nil || !expireAt.After(now) {
			return model.NewError(model.ErrorConflict, "COUPON_EXPIRED", "该优惠券已过有效截止日期")
		}
		claimedByUser, err := tx.UserCoupons().CountByCouponAndUser(ctx, tpl.ID, userID)
		if err != nil {
			return mapClientCouponError(err)
		}
		if tpl.PerUserLimit > 0 && claimedByUser >= tpl.PerUserLimit {
			return model.NewError(model.ErrorConflict, "COUPON_LIMIT_EXCEEDED", "已达到该优惠券每人限领上限")
		}
		if err := tx.Coupons().IncrementClaimed(ctx, tpl.ID, claimedByUser == 0); err != nil {
			return mapClientCouponError(err)
		}
		created, err := tx.UserCoupons().Create(ctx, tpl.ID, userID, expireAt, now)
		if err != nil {
			return mapClientCouponError(err)
		}
		out = toClientUserCouponModel(created, tpl, now)
		return nil
	})
	return out, err
}

// openClientProductDB 统一经 ProductDBManager 获取产品子库连接池并转换连接状态错误。
func openClientProductDB(ctx context.Context, manager *productdata.ProductDBManager, productID int) (*productdata.ProductData, error) {
	db, err := manager.Get(ctx, productID)
	if err == nil {
		return db, nil
	}
	switch {
	case errors.Is(err, productdata.ErrProductNotFound):
		return nil, model.NewError(model.ErrorNotFound, "PRODUCT_NOT_FOUND", "指定产品不存在")
	case errors.Is(err, productdata.ErrProductNotReady):
		return nil, model.NewError(model.ErrorForbidden, "PRODUCT_UNAVAILABLE", "指定产品尚未就绪或已停用")
	case errors.Is(err, productdata.ErrProductDBUnavailable):
		return nil, model.WrapError(model.ErrorUnavailable, "PRODUCT_DB_UNAVAILABLE", "目标产品数据库暂不可用", err)
	default:
		return nil, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
}

// toClientCouponModel 将优惠券模板实体转换为 C 端公开领券 DTO。
func toClientCouponModel(row *productent.Coupon) model.ClientCoupon {
	planTypes := row.PlanTypes
	if planTypes == nil {
		planTypes = []int{}
	}
	planIDs := row.PlanIds
	if planIDs == nil {
		planIDs = []int{}
	}
	return model.ClientCoupon{
		ID:             row.ID,
		Code:           row.Code,
		Name:           row.Name,
		ScopeType:      row.ScopeType,
		PlanTypes:      planTypes,
		PlanIDs:        planIDs,
		DiscountType:   row.DiscountType,
		DiscountValue:  row.DiscountValue,
		MinAmountCents: row.MinAmountCents,
		ClaimStartAt:   row.ClaimStartAt,
		ClaimEndAt:     row.ClaimEndAt,
		ExpireType:     row.ExpireType,
		ExpireDays:     row.ExpireDays,
		ExpireAt:       row.ExpireAt,
		TotalCount:     row.TotalCount,
		ClaimedCount:   row.ClaimedCount,
		PerUserLimit:   row.PerUserLimit,
	}
}

// toClientUserCouponModel 将用户持券实体与对应模板信息组装为“我的优惠券”领域对象。
func toClientUserCouponModel(row *productent.UserCoupon, tpl *productent.Coupon, now time.Time) model.ClientUserCoupon {
	item := model.ClientUserCoupon{
		ID:        row.ID,
		CouponID:  row.CouponID,
		Status:    row.Status,
		IsExpired: row.Status == sharedmodel.UserCouponStatusUnused && !row.ExpireAt.After(now),
		OrderNo:   row.OrderNo,
		ExpireAt:  row.ExpireAt,
		ClaimedAt: row.ClaimedAt,
		UsedAt:    row.UsedAt,
		PlanTypes: []int{},
		PlanIDs:   []int{},
	}
	if tpl != nil {
		item.CouponCode = tpl.Code
		item.CouponName = tpl.Name
		item.ScopeType = tpl.ScopeType
		if tpl.PlanTypes != nil {
			item.PlanTypes = tpl.PlanTypes
		}
		if tpl.PlanIds != nil {
			item.PlanIDs = tpl.PlanIds
		}
		item.DiscountType = tpl.DiscountType
		item.DiscountValue = tpl.DiscountValue
		item.MinAmountCents = tpl.MinAmountCents
	}
	return item
}

// mapClientCouponError 将产品子库领券与查询错误映射为标准 C 端错误码。
func mapClientCouponError(err error) error {
	if err == nil {
		return nil
	}
	var domainErr *model.Error
	if errors.As(err, &domainErr) {
		return err
	}
	if errors.Is(err, coupondata.ErrCouponQuotaExhausted) {
		return model.NewError(model.ErrorConflict, "COUPON_QUOTA_EXHAUSTED", "优惠券已领完")
	}
	if productent.IsNotFound(err) {
		return model.NewError(model.ErrorNotFound, "COUPON_NOT_FOUND", "优惠券不存在或已下架")
	}
	return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
}
