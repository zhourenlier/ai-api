package biz

import (
	"context"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

const settingCacheDoubleDeleteDelay = 500 * time.Millisecond

// ProductSettingUsecase 负责管理端查看与修改单个产品子库的注册/登录开关与设备上限设置。
type ProductSettingUsecase struct {
	settings repository.ProductSettingRepository
	cache    *redisx.Cache
}

// NewProductSettingUsecase 创建产品认证设置业务用例，修改后主动失效对应产品的 Redis 缓存。
func NewProductSettingUsecase(settings repository.ProductSettingRepository, cache *redisx.Cache) *ProductSettingUsecase {
	return &ProductSettingUsecase{settings: settings, cache: cache}
}

// GetAuth 读取指定产品子库的认证开关设置。
func (u *ProductSettingUsecase) GetAuth(ctx context.Context, productID int) (model.ProductAuthSetting, error) {
	return u.settings.GetAuth(ctx, productID)
}

// UpdateAuth 校验并更新指定产品子库的认证开关设置，提交后同步删除 Redis 缓存并触发非阻塞延迟双删。
func (u *ProductSettingUsecase) UpdateAuth(ctx context.Context, productID int, input model.ProductAuthSetting, operatorID int) (model.ProductAuthSetting, error) {
	if msg := model.ValidateProductAuthSetting(input); msg != "" {
		return model.ProductAuthSetting{}, model.NewError(model.ErrorInvalid, "INVALID_SETTING", msg)
	}
	var updatedBy *int
	if operatorID > 0 {
		updatedBy = &operatorID
	}
	saved, err := u.settings.SaveAuth(ctx, productID, input, updatedBy)
	if err != nil {
		return model.ProductAuthSetting{}, err
	}
	if u.cache != nil {
		cacheKey := rediskeys.ProductSetting(productID, sharedmodel.SettingKeyAuth)
		_ = u.cache.Delete(ctx, cacheKey)
		go deleteSettingCacheDelayed(u.cache, cacheKey)
	}
	return saved, nil
}

// deleteSettingCacheDelayed 在配置更新后延迟执行一次二次删缓存，缩小并发读回填旧值的窗口。
func deleteSettingCacheDelayed(cache *redisx.Cache, cacheKey string) {
	timer := time.NewTimer(settingCacheDoubleDeleteDelay)
	defer timer.Stop()
	<-timer.C
	delCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = cache.Delete(delCtx, cacheKey)
}
