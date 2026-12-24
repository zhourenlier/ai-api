package biz

import (
	"context"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/api/internal/repository"
	"project.com/services/api/model"
)

// AuthConfigUsecase 负责按产品 ID 读取并缓存当前产品的用户注册/登录开关、设备上限及启用的第三方登录平台。
type AuthConfigUsecase struct {
	settings repository.SettingRepository
	oauth    repository.OAuthRepository
	cache    *redisx.Cache
}

// NewAuthConfigUsecase 创建带 5 分钟 Redis 缓存（异常降级回源）的产品认证配置用例。
func NewAuthConfigUsecase(settings repository.SettingRepository, oauth repository.OAuthRepository, cache *redisx.Cache) *AuthConfigUsecase {
	return &AuthConfigUsecase{settings: settings, oauth: oauth, cache: cache}
}

// GetSetting 读取指定产品的完整认证设置，供注册、登录与前端开关查询共用。
func (u *AuthConfigUsecase) GetSetting(ctx context.Context, productID int) (sharedmodel.AuthSetting, error) {
	if u == nil || u.settings == nil {
		return sharedmodel.DefaultAuthSetting(), nil
	}
	setting, found, err := redisx.GetOrLoad(ctx, u.cache, rediskeys.ProductSetting(productID, sharedmodel.SettingKeyAuth), redisx.CacheOptions{
		TTL: 5 * time.Minute,
	}, func(loadCtx context.Context) (sharedmodel.AuthSetting, bool, error) {
		loaded, getErr := u.settings.GetAuth(loadCtx, productID)
		if getErr != nil {
			return sharedmodel.AuthSetting{}, false, getErr
		}
		return loaded, true, nil
	})
	if err != nil {
		return sharedmodel.AuthSetting{}, err
	}
	if !found {
		return sharedmodel.DefaultAuthSetting(), nil
	}
	return sharedmodel.NormalizeAuthSetting(setting), nil
}

// GetConfig 返回面向客户端展示的当前产品注册、登录开关及各终端已启用的第三方登录平台列表。
func (u *AuthConfigUsecase) GetConfig(ctx context.Context, target model.ProductTarget) (model.AuthConfig, error) {
	setting, err := u.GetSetting(ctx, target.ID)
	if err != nil {
		return model.AuthConfig{}, err
	}
	webProviders, mpProviders, miniProviders := []string{}, []string{}, []string{}
	if u.oauth != nil {
		apps, oauthErr := u.oauth.ListEnabledProductApps(ctx, target.ID)
		if oauthErr == nil {
			webProviders, mpProviders, miniProviders = groupEnabledOAuthProviders(apps)
		}
	}
	return model.AuthConfig{
		PasswordRegisterEnabled: setting.PasswordRegisterEnabled,
		PasswordLoginEnabled:    setting.PasswordLoginEnabled,
		WebOAuthProviders:       webProviders,
		MPOAuthProviders:        mpProviders,
		MiniAppOAuthProviders:   miniProviders,
	}, nil
}

// groupEnabledOAuthProviders 按终端形态去重聚合产品已启用的第三方登录平台语义码列表。
func groupEnabledOAuthProviders(apps []model.ProductOAuthConfigItem) ([]string, []string, []string) {
	webList, mpList, miniList := []string{}, []string{}, []string{}
	webSeen, mpSeen, miniSeen := map[string]struct{}{}, map[string]struct{}{}, map[string]struct{}{}
	for _, app := range apps {
		code := sharedmodel.OAuthProviderCode(app.Provider)
		if code == "" || !sharedmodel.IsSupportedOAuthAppType(app.Provider, app.AppType) {
			continue
		}
		switch app.AppType {
		case sharedmodel.OAuthAppTypeWeb:
			if _, ok := webSeen[code]; !ok {
				webSeen[code] = struct{}{}
				webList = append(webList, code)
			}
		case sharedmodel.OAuthAppTypeMP:
			if _, ok := mpSeen[code]; !ok {
				mpSeen[code] = struct{}{}
				mpList = append(mpList, code)
			}
		case sharedmodel.OAuthAppTypeMiniApp:
			if _, ok := miniSeen[code]; !ok {
				miniSeen[code] = struct{}{}
				miniList = append(miniList, code)
			}
		}
	}
	return webList, mpList, miniList
}
