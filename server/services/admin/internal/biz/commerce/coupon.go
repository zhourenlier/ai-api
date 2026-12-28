package commerce

import (
	"context"
	"strings"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	commercerepo "project.com/services/admin/internal/repository/commerce"
	"project.com/services/admin/model"
)

// CouponUsecase 承载管理端优惠券模板 CRUD（含写后主动失效公开券缓存）、定向派发、单张作废与使用记录查询业务逻辑。
type CouponUsecase struct {
	coupons commercerepo.CouponRepository
	cache   *redisx.Cache
}

// NewCouponUsecase 创建管理端优惠券业务用例。
func NewCouponUsecase(coupons commercerepo.CouponRepository, cache *redisx.Cache) *CouponUsecase {
	return &CouponUsecase{coupons: coupons, cache: cache}
}

// List 按关键词、状态与公开属性分页查询指定产品下的未软删优惠券模板列表。
func (u *CouponUsecase) List(ctx context.Context, productID int, filter model.CouponListFilter, page model.Page) ([]model.Coupon, int, error) {
	if filter.Status != nil && !sharedmodel.IsValidCouponStatus(*filter.Status) {
		return nil, 0, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "优惠券状态仅允许 0(禁用) 或 1(启用)")
	}
	return u.coupons.List(ctx, productID, filter, page.Normalize())
}

// GetByID 按主键 ID 查询单条未软删优惠券模板详情。
func (u *CouponUsecase) GetByID(ctx context.Context, productID, couponID int) (model.Coupon, error) {
	if couponID <= 0 {
		return model.Coupon{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "优惠券 ID 必须为正整数")
	}
	return u.coupons.GetByID(ctx, productID, couponID)
}

// Create 校验并新增一条优惠券模板记录。
func (u *CouponUsecase) Create(ctx context.Context, productID int, input model.CouponUpsertInput) (model.Coupon, error) {
	normalized, err := normalizeCouponUpsertInput(input)
	if err != nil {
		return model.Coupon{}, err
	}
	created, err := u.coupons.Create(ctx, productID, normalized)
	if err != nil {
		return model.Coupon{}, err
	}
	u.invalidatePublicCouponsCache(ctx, productID)
	return created, nil
}

// Update 校验并更新指定优惠券模板配置。
func (u *CouponUsecase) Update(ctx context.Context, productID, couponID int, input model.CouponUpsertInput) (model.Coupon, error) {
	if couponID <= 0 {
		return model.Coupon{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "优惠券 ID 必须为正整数")
	}
	normalized, err := normalizeCouponUpsertInput(input)
	if err != nil {
		return model.Coupon{}, err
	}
	updated, err := u.coupons.Update(ctx, productID, couponID, normalized)
	if err != nil {
		return model.Coupon{}, err
	}
	u.invalidatePublicCouponsCache(ctx, productID)
	return updated, nil
}

// Delete 对指定优惠券模板执行软删除。
func (u *CouponUsecase) Delete(ctx context.Context, productID, couponID int) error {
	if couponID <= 0 {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "优惠券 ID 必须为正整数")
	}
	affected, err := u.coupons.SoftDelete(ctx, productID, couponID, time.Now().UTC())
	if err != nil {
		return err
	}
	if affected == 0 {
		return model.NewError(model.ErrorNotFound, "COUPON_NOT_FOUND", "优惠券不存在或已删除")
	}
	u.invalidatePublicCouponsCache(ctx, productID)
	return nil
}

// invalidatePublicCouponsCache 在后台修改优惠券模板后使用短超时上下文主动失效 C 端公开领券缓存。
func (u *CouponUsecase) invalidatePublicCouponsCache(ctx context.Context, productID int) {
	if u.cache == nil || productID <= 0 {
		return
	}
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	_ = u.cache.Delete(cacheCtx, rediskeys.PublicCoupons(productID))
}

// GrantToUser 由后台管理员向指定用户 ID 定向派发一张优惠券。
func (u *CouponUsecase) GrantToUser(ctx context.Context, productID, couponID, userID int) (model.UserCoupon, error) {
	if couponID <= 0 || userID <= 0 {
		return model.UserCoupon{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "优惠券 ID 与用户 ID 必须为正整数")
	}
	return u.coupons.GrantToUser(ctx, productID, couponID, userID, time.Now().UTC())
}

// ListUserCoupons 分页查询指定产品下的用户持券明细列表。
func (u *CouponUsecase) ListUserCoupons(ctx context.Context, productID int, filter model.UserCouponListFilter, page model.Page) ([]model.UserCoupon, int, error) {
	return u.coupons.ListUserCoupons(ctx, productID, filter, page.Normalize())
}

// RevokeUserCoupon 紧急作废单张未使用的用户优惠券，避免误发全免券产生损失。
func (u *CouponUsecase) RevokeUserCoupon(ctx context.Context, productID, userCouponID int) error {
	if userCouponID <= 0 {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "用户持券 ID 必须为正整数")
	}
	affected, err := u.coupons.RevokeUserCoupon(ctx, productID, userCouponID, time.Now().UTC())
	if err != nil {
		return err
	}
	if affected == 0 {
		return model.NewError(model.ErrorConflict, "USER_COUPON_NOT_REVOCABLE", "该优惠券不存在或非未使用状态，无法作废")
	}
	return nil
}

// ListUsages 分页查询指定产品下的优惠券核销与原路退回记录。
func (u *CouponUsecase) ListUsages(ctx context.Context, productID int, filter model.CouponUsageListFilter, page model.Page) ([]model.CouponUsage, int, error) {
	return u.coupons.ListUsages(ctx, productID, filter, page.Normalize())
}

// normalizeCouponUpsertInput 清洗并强校验优惠券模板编码、名称、范围、折扣、时效与库存边界。
func normalizeCouponUpsertInput(input model.CouponUpsertInput) (model.CouponUpsertInput, error) {
	input.Code = strings.TrimSpace(input.Code)
	if !sharedmodel.IsValidCouponCode(input.Code) {
		return model.CouponUpsertInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "优惠券编码需为 2~64 位字母、数字、下划线或短横线")
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len([]rune(input.Name)) > 100 {
		return model.CouponUpsertInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "优惠券名称不能为空且不超过 100 个字符")
	}
	input.Remark = strings.TrimSpace(input.Remark)
	if len([]rune(input.Remark)) > 255 {
		return model.CouponUpsertInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "备注不能超过 255 个字符")
	}
	if !sharedmodel.IsValidCouponStatus(input.Status) {
		return model.CouponUpsertInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "优惠券状态仅允许 0(禁用) 或 1(启用)")
	}
	if input.ClaimStartAt != nil && input.ClaimEndAt != nil && input.ClaimEndAt.Before(*input.ClaimStartAt) {
		return model.CouponUpsertInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "领取截止时间不得早于开始时间")
	}
	rule := sharedmodel.CouponRule{
		ScopeType:      input.ScopeType,
		PlanTypes:      input.PlanTypes,
		PlanIDs:        input.PlanIDs,
		DiscountType:   input.DiscountType,
		DiscountValue:  input.DiscountValue,
		MinAmountCents: input.MinAmountCents,
	}
	if err := sharedmodel.ValidateCouponRule(rule, input.ExpireType, input.ExpireDays, input.ExpireAt, input.TotalCount, input.PerUserLimit); err != nil {
		return model.CouponUpsertInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", err.Error())
	}
	return input, nil
}
