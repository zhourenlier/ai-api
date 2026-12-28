package commerce

import (
	"context"
	"strings"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/api/internal/repository"
	"project.com/services/api/model"
)

const (
	couponClaimLockTTL   = 5 * time.Second
	publicCouponCacheTTL = 60 * time.Second
)

// CouponUsecase 承载用户端领券中心（60s 短 TTL 缓存）、口令兑券（含用户级并发锁防超领）与我的优惠券查询业务逻辑。
type CouponUsecase struct {
	coupons repository.CouponRepository
	cache   *redisx.Cache
	locker  *redisx.Locker
}

// NewCouponUsecase 创建用户端优惠券业务用例。
func NewCouponUsecase(coupons repository.CouponRepository, cache *redisx.Cache, locker *redisx.Locker) *CouponUsecase {
	return &CouponUsecase{coupons: coupons, cache: cache, locker: locker}
}

// ListPublic 返回当前产品下对 C 端公开可领取的优惠券列表（优先命中 60s 短 TTL Redis 缓存，异常降级回源产品子库）。
func (u *CouponUsecase) ListPublic(ctx context.Context, target model.ProductTarget) ([]model.ClientCoupon, error) {
	if u.cache == nil {
		return u.coupons.ListPublicClaimable(ctx, target.ID, time.Now().UTC())
	}
	items, found, err := redisx.GetOrLoad(ctx, u.cache, rediskeys.PublicCoupons(target.ID), redisx.CacheOptions{
		TTL: publicCouponCacheTTL,
	}, func(loadCtx context.Context) ([]model.ClientCoupon, bool, error) {
		list, listErr := u.coupons.ListPublicClaimable(loadCtx, target.ID, time.Now().UTC())
		if listErr != nil {
			return nil, false, listErr
		}
		return list, true, nil
	})
	if err != nil {
		return u.coupons.ListPublicClaimable(ctx, target.ID, time.Now().UTC())
	}
	if !found || items == nil {
		return []model.ClientCoupon{}, nil
	}
	return items, nil
}

// Claim 领取指定 ID 的公开优惠券，配合用户级分布式锁防止高并发连点穿透每人限领上限。
func (u *CouponUsecase) Claim(ctx context.Context, target model.ProductTarget, couponID, userID int) (model.ClientUserCoupon, error) {
	if couponID <= 0 || userID <= 0 {
		return model.ClientUserCoupon{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "优惠券 ID 与用户 ID 必须为正整数")
	}
	return u.withUserClaimLock(ctx, target.ID, userID, func(runCtx context.Context) (model.ClientUserCoupon, error) {
		return u.coupons.ClaimByID(runCtx, target.ID, couponID, userID, time.Now().UTC())
	})
}

// Redeem 凭优惠券兑换码领取优惠券（同时支持公开券与隐藏全免券），并受用户级并发锁保护。
func (u *CouponUsecase) Redeem(ctx context.Context, target model.ProductTarget, code string, userID int) (model.ClientUserCoupon, error) {
	cleaned := strings.TrimSpace(code)
	if !sharedmodel.IsValidCouponCode(cleaned) {
		return model.ClientUserCoupon{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "请输入有效的优惠券兑换码")
	}
	if userID <= 0 {
		return model.ClientUserCoupon{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "用户 ID 必须为正整数")
	}
	return u.withUserClaimLock(ctx, target.ID, userID, func(runCtx context.Context) (model.ClientUserCoupon, error) {
		return u.coupons.RedeemByCode(runCtx, target.ID, cleaned, userID, time.Now().UTC())
	})
}

// ListMyCoupons 分页查询当前登录用户的“我的优惠券”列表。
func (u *CouponUsecase) ListMyCoupons(ctx context.Context, target model.ProductTarget, userID int, status *int, page, pageSize int) ([]model.ClientUserCoupon, int, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	return u.coupons.ListMyCoupons(ctx, repository.MyCouponsQuery{
		ProductID: target.ID,
		UserID:    userID,
		Status:    status,
		Offset:    (page - 1) * pageSize,
		Limit:     pageSize,
		Now:       time.Now().UTC(),
	})
}

// withUserClaimLock 在 Redis 锁可用时按 (productID, userID) 串行化领券/兑券操作，锁不可用时平滑退回数据库行锁保护。
func (u *CouponUsecase) withUserClaimLock(
	ctx context.Context,
	productID, userID int,
	fn func(context.Context) (model.ClientUserCoupon, error),
) (model.ClientUserCoupon, error) {
	if u.locker == nil {
		return fn(ctx)
	}
	var out model.ClientUserCoupon
	err := u.locker.WithLock(ctx, rediskeys.CouponClaimLock(productID, userID), redisx.LockOptions{
		TTL:         couponClaimLockTTL,
		WaitTimeout: 2 * time.Second,
	}, func(runCtx context.Context) error {
		var runErr error
		out, runErr = fn(runCtx)
		return runErr
	})
	return out, err
}
