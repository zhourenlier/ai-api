package biz

import (
	"context"
	"errors"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/api/internal/repository"
	"project.com/services/api/model"
)

const (
	planCacheTTL     = 5 * time.Minute
	planCacheNullTTL = 30 * time.Second
)

// PlanUsecase 承载用户端按套餐类型拉取启用列表与查询唯一套餐详情的缓存读用例。
type PlanUsecase struct {
	plans repository.PlanRepository
	cache *redisx.Cache
}

// NewPlanUsecase 创建用户端套餐只读查询用例。
func NewPlanUsecase(plans repository.PlanRepository, cache *redisx.Cache) *PlanUsecase {
	return &PlanUsecase{plans: plans, cache: cache}
}

// ListByType 按套餐类型查询当前产品启用态套餐列表，优先命中 Redis 缓存并在异常时自动回源产品子库。
func (u *PlanUsecase) ListByType(ctx context.Context, target model.ProductTarget, planType int) ([]model.ClientPlan, error) {
	if !sharedmodel.IsValidPlanType(planType) {
		return nil, model.NewError(model.ErrorInvalid, "INVALID_PLAN_TYPE", "不支持的套餐类型，仅支持 1(会员套餐) 或 2(积分套餐)")
	}
	if u.cache == nil {
		return u.plans.ListActiveByType(ctx, target.ID, planType)
	}
	items, found, err := redisx.GetOrLoad(ctx, u.cache, rediskeys.ProductPlanList(target.ID, planType), redisx.CacheOptions{
		TTL:     planCacheTTL,
		NullTTL: planCacheNullTTL,
	}, func(loadCtx context.Context) ([]model.ClientPlan, bool, error) {
		loaded, loadErr := u.plans.ListActiveByType(loadCtx, target.ID, planType)
		if loadErr != nil {
			return nil, false, loadErr
		}
		return loaded, true, nil
	})
	if err != nil {
		return nil, err
	}
	if !found || items == nil {
		return []model.ClientPlan{}, nil
	}
	return items, nil
}

// GetByID 查询当前产品下唯一启用态套餐详情，使用防穿透短 TTL 空值缓存并在 Redis 异常时回源产品子库。
func (u *PlanUsecase) GetByID(ctx context.Context, target model.ProductTarget, planID int) (model.ClientPlan, error) {
	if planID <= 0 {
		return model.ClientPlan{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "套餐 ID 必须为正整数")
	}
	if u.cache == nil {
		return u.plans.GetActiveByID(ctx, target.ID, planID)
	}
	item, found, err := redisx.GetOrLoad(ctx, u.cache, rediskeys.ProductPlanDetail(target.ID, planID), redisx.CacheOptions{
		TTL:     planCacheTTL,
		NullTTL: planCacheNullTTL,
	}, func(loadCtx context.Context) (model.ClientPlan, bool, error) {
		loaded, loadErr := u.plans.GetActiveByID(loadCtx, target.ID, planID)
		if loadErr != nil {
			var domErr *model.Error
			if errors.As(loadErr, &domErr) && domErr.Kind == model.ErrorNotFound && domErr.Code == "PLAN_NOT_FOUND" {
				return model.ClientPlan{}, false, nil
			}
			return model.ClientPlan{}, false, loadErr
		}
		return loaded, true, nil
	})
	if err != nil {
		return model.ClientPlan{}, err
	}
	if !found {
		return model.ClientPlan{}, model.NewError(model.ErrorNotFound, "PLAN_NOT_FOUND", "套餐不存在或已下架")
	}
	return item, nil
}
