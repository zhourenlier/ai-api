package biz

import (
	"context"
	"strings"

	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/oauthx"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

// OAuthAppUsecase 承载管理端第三方开放平台主体、应用账号池及产品选用配置的业务规则。
type OAuthAppUsecase struct {
	repo     *repository.OAuthAppRepository
	registry *oauthx.Registry
	cache    *redisx.Cache
}

// NewOAuthAppUsecase 创建管理端第三方登录配置业务用例。
func NewOAuthAppUsecase(
	repo *repository.OAuthAppRepository,
	registry *oauthx.Registry,
	cache *redisx.Cache,
) *OAuthAppUsecase {
	return &OAuthAppUsecase{repo: repo, registry: registry, cache: cache}
}

// ListSubjects 按条件查询开放平台开发者主体列表。
func (u *OAuthAppUsecase) ListSubjects(ctx context.Context, filter model.OAuthSubjectFilter) ([]model.OAuthSubjectItem, error) {
	return u.repo.ListSubjects(ctx, filter)
}

// CreateSubject 校验平台与主体名称并创建新的开放平台开发者主体。
func (u *OAuthAppUsecase) CreateSubject(ctx context.Context, input model.CreateOAuthSubjectInput) (model.OAuthSubjectItem, error) {
	if !sharedmodel.IsValidOAuthProvider(input.Provider) {
		return model.OAuthSubjectItem{}, model.NewError(model.ErrorInvalid, "INVALID_OAUTH_PROVIDER", "不支持的第三方平台")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return model.OAuthSubjectItem{}, model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "主体名称不能为空")
	}
	status := sharedmodel.OAuthStatusEnabled
	if input.Status != nil {
		if !sharedmodel.IsValidOAuthStatus(*input.Status) {
			return model.OAuthSubjectItem{}, model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "状态仅允许 0 或 1")
		}
		status = *input.Status
	}
	return u.repo.CreateSubject(ctx, input.Provider, name, status, strings.TrimSpace(input.Remark))
}

// UpdateSubject 校验并更新开放平台主体的名称、状态或备注。
func (u *OAuthAppUsecase) UpdateSubject(ctx context.Context, id int, input model.UpdateOAuthSubjectInput) (model.OAuthSubjectItem, error) {
	update := model.UpdateOAuthSubjectInput{}
	if input.Name != nil {
		trimmed := strings.TrimSpace(*input.Name)
		if trimmed == "" {
			return model.OAuthSubjectItem{}, model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "主体名称不能为空")
		}
		update.Name = &trimmed
	}
	if input.Status != nil {
		if !sharedmodel.IsValidOAuthStatus(*input.Status) {
			return model.OAuthSubjectItem{}, model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "状态仅允许 0 或 1")
		}
		update.Status = input.Status
	}
	if input.Remark != nil {
		trimmed := strings.TrimSpace(*input.Remark)
		update.Remark = &trimmed
	}
	return u.repo.UpdateSubject(ctx, id, update)
}

// DeleteSubject 删除未被应用引用的开放平台主体。
func (u *OAuthAppUsecase) DeleteSubject(ctx context.Context, id int) error {
	return u.repo.DeleteSubject(ctx, id)
}

// ListApps 按条件查询全局第三方应用账号池列表。
func (u *OAuthAppUsecase) ListApps(ctx context.Context, filter model.OAuthAppFilter) ([]model.OAuthAppItem, error) {
	return u.repo.ListApps(ctx, filter)
}

// ListOptions 返回产品设置下拉所需的全部启用主体与启用应用账号。
func (u *OAuthAppUsecase) ListOptions(ctx context.Context) (model.OAuthAppOptions, error) {
	return u.repo.ListEnabledOptions(ctx)
}

// CreateApp 校验平台形态、加密存储 AppSecret 并在账号池中新增应用配置。
func (u *OAuthAppUsecase) CreateApp(ctx context.Context, input model.CreateOAuthAppInput) (model.OAuthAppItem, error) {
	if !sharedmodel.IsValidOAuthProvider(input.Provider) {
		return model.OAuthAppItem{}, model.NewError(model.ErrorInvalid, "INVALID_OAUTH_PROVIDER", "不支持的第三方平台")
	}
	if !sharedmodel.IsValidOAuthAppType(input.AppType) {
		return model.OAuthAppItem{}, model.NewError(model.ErrorInvalid, "INVALID_OAUTH_APP_TYPE", "不支持的应用终端形态")
	}
	name := strings.TrimSpace(input.Name)
	appID := strings.TrimSpace(input.AppID)
	secret := strings.TrimSpace(input.Config.AppSecret)
	if name == "" || appID == "" || secret == "" {
		return model.OAuthAppItem{}, model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "应用名称、AppID 与 AppSecret 不能为空")
	}
	if err := u.validateSubjectMatch(ctx, input.Provider, input.SubjectID); err != nil {
		return model.OAuthAppItem{}, err
	}
	cfg, err := u.buildStoredAppConfig(input.Provider, input.AppType, nil, input.Config)
	if err != nil {
		return model.OAuthAppItem{}, err
	}
	status := sharedmodel.OAuthStatusEnabled
	if input.Status != nil {
		if !sharedmodel.IsValidOAuthStatus(*input.Status) {
			return model.OAuthAppItem{}, model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "状态仅允许 0 或 1")
		}
		status = *input.Status
	}
	return u.repo.CreateApp(ctx, repository.CreateOAuthAppRecord{
		Provider:  input.Provider,
		AppType:   input.AppType,
		SubjectID: input.SubjectID,
		Name:      name,
		AppID:     appID,
		Config:    cfg,
		Status:    status,
		Remark:    strings.TrimSpace(input.Remark),
	})
}

// UpdateApp 编辑第三方应用账号配置；当 AppSecret 留空时保留原密文，更新成功后联动清理全部引用该应用的产品的 Redis 缓存。
func (u *OAuthAppUsecase) UpdateApp(ctx context.Context, id int, input model.UpdateOAuthAppInput) (model.OAuthAppItem, error) {
	current, err := u.repo.GetAppRecord(ctx, id)
	if err != nil {
		return model.OAuthAppItem{}, err
	}
	update := repository.UpdateOAuthAppRecord{ClearSubject: input.ClearSubject}
	if !input.ClearSubject && input.SubjectID != nil {
		if err := u.validateSubjectMatch(ctx, current.Provider, input.SubjectID); err != nil {
			return model.OAuthAppItem{}, err
		}
		update.SubjectID = input.SubjectID
	}
	if input.Name != nil {
		trimmed := strings.TrimSpace(*input.Name)
		if trimmed == "" {
			return model.OAuthAppItem{}, model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "应用名称不能为空")
		}
		update.Name = &trimmed
	}
	if input.AppID != nil {
		trimmed := strings.TrimSpace(*input.AppID)
		if trimmed == "" {
			return model.OAuthAppItem{}, model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "AppID 不能为空")
		}
		update.AppID = &trimmed
	}
	if input.Config != nil {
		cfg, cfgErr := u.buildStoredAppConfig(current.Provider, current.AppType, &current.Config, *input.Config)
		if cfgErr != nil {
			return model.OAuthAppItem{}, cfgErr
		}
		update.Config = &cfg
	}
	if input.Status != nil {
		if !sharedmodel.IsValidOAuthStatus(*input.Status) {
			return model.OAuthAppItem{}, model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "状态仅允许 0 或 1")
		}
		update.Status = input.Status
	}
	if input.Remark != nil {
		trimmed := strings.TrimSpace(*input.Remark)
		update.Remark = &trimmed
	}
	updated, err := u.repo.UpdateApp(ctx, id, update)
	if err != nil {
		return model.OAuthAppItem{}, err
	}
	u.evictAffectedProductCaches(ctx, id)
	return updated, nil
}

// evictAffectedProductCaches 反查所有引用指定应用账号的产品并主动删除其 Redis OAuth 配置缓存，防止改密或停用后残留旧配置。
func (u *OAuthAppUsecase) evictAffectedProductCaches(ctx context.Context, oauthAppID int) {
	if u.cache == nil {
		return
	}
	productIDs, err := u.repo.ListProductIDsByOAuthAppID(ctx, oauthAppID)
	if err != nil {
		return
	}
	for _, pid := range productIDs {
		_ = u.cache.Delete(ctx, rediskeys.ProductOAuthConfig(pid))
	}
}

// DeleteApp 删除未被产品引用的第三方应用账号。
func (u *OAuthAppUsecase) DeleteApp(ctx context.Context, id int) error {
	return u.repo.DeleteApp(ctx, id)
}

// GetProductSetting 查询指定产品当前的第三方登录应用选用配置。
func (u *OAuthAppUsecase) GetProductSetting(ctx context.Context, productID int) (model.ProductOAuthSetting, error) {
	return u.repo.GetProductSetting(ctx, productID)
}

// UpdateProductSetting 校验应用状态、同平台主体一致性及默认路由唯一性后覆盖保存产品配置，并主动失效 Redis 缓存。
func (u *OAuthAppUsecase) UpdateProductSetting(
	ctx context.Context,
	productID int,
	updatedBy int,
	inputs []model.ProductOAuthAppBindingInput,
) (model.ProductOAuthSetting, error) {
	appIDs := make([]int, 0, len(inputs))
	seen := make(map[int]struct{}, len(inputs))
	for _, item := range inputs {
		if item.OAuthAppID <= 0 {
			return model.ProductOAuthSetting{}, model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "oauthAppId 必须为正整数")
		}
		if _, dup := seen[item.OAuthAppID]; dup {
			return model.ProductOAuthSetting{}, model.NewError(model.ErrorInvalid, "DUPLICATE_OAUTH_APP", "同一产品不能重复绑定相同的第三方应用")
		}
		seen[item.OAuthAppID] = struct{}{}
		appIDs = append(appIDs, item.OAuthAppID)
	}
	appMap, err := u.repo.GetAppRecordsByIDs(ctx, appIDs)
	if err != nil {
		return model.ProductOAuthSetting{}, err
	}

	bindings := make([]repository.ProductOAuthBindingRecord, 0, len(inputs))
	providerSubject := make(map[int]int)
	type slotKey struct {
		provider int
		appType  int
	}
	slotDefaultSet := make(map[slotKey]bool)

	for _, item := range inputs {
		app, ok := appMap[item.OAuthAppID]
		if !ok {
			return model.ProductOAuthSetting{}, model.NewError(model.ErrorNotFound, "OAUTH_APP_NOT_FOUND", "所选第三方应用账号不存在")
		}
		enabled := item.Enabled == nil || *item.Enabled
		if enabled && app.Status != sharedmodel.OAuthStatusEnabled {
			return model.ProductOAuthSetting{}, model.NewError(model.ErrorConflict, "OAUTH_APP_DISABLED", "已停用的第三方应用账号不能启用")
		}
		if enabled && app.SubjectID != nil && *app.SubjectID > 0 {
			if existingSub, exists := providerSubject[app.Provider]; exists && existingSub != *app.SubjectID {
				return model.ProductOAuthSetting{}, model.NewError(model.ErrorConflict, "OAUTH_SUBJECT_MISMATCH", "同一产品在同一平台下启用的多个应用必须归属同一个开放平台主体，以保障 UnionID 互通")
			}
			providerSubject[app.Provider] = *app.SubjectID
		}
		isDefault := item.IsDefault != nil && *item.IsDefault
		sk := slotKey{provider: app.Provider, appType: app.AppType}
		if enabled && isDefault {
			if slotDefaultSet[sk] {
				isDefault = false
			} else {
				slotDefaultSet[sk] = true
			}
		}
		bindings = append(bindings, repository.ProductOAuthBindingRecord{
			Provider:   app.Provider,
			AppType:    app.AppType,
			OAuthAppID: app.ID,
			IsDefault:  isDefault,
			Enabled:    enabled,
		})
	}
	for i := range bindings {
		if !bindings[i].Enabled {
			bindings[i].IsDefault = false
			continue
		}
		sk := slotKey{provider: bindings[i].Provider, appType: bindings[i].AppType}
		if !slotDefaultSet[sk] {
			bindings[i].IsDefault = true
			slotDefaultSet[sk] = true
		}
	}

	saved, err := u.repo.ReplaceProductSetting(ctx, productID, updatedBy, bindings)
	if err != nil {
		return model.ProductOAuthSetting{}, err
	}
	if u.cache != nil {
		_ = u.cache.Delete(ctx, rediskeys.ProductOAuthConfig(productID))
	}
	return saved, nil
}

// validateSubjectMatch 校验可选主体是否存在且与目标应用归属同一第三方平台。
func (u *OAuthAppUsecase) validateSubjectMatch(ctx context.Context, provider int, subjectID *int) error {
	if subjectID == nil || *subjectID <= 0 {
		return nil
	}
	sub, err := u.repo.GetSubject(ctx, *subjectID)
	if err != nil {
		return err
	}
	if sub.Provider != provider {
		return model.NewError(model.ErrorInvalid, "OAUTH_SUBJECT_PROVIDER_MISMATCH", "所选开放平台主体与当前应用的平台不一致")
	}
	return nil
}

// buildStoredAppConfig 合并并校验 JSONB 配置项，对明文 AppSecret 执行 AES-256-GCM 加密。
func (u *OAuthAppUsecase) buildStoredAppConfig(
	provider int,
	appType int,
	existing *sharedmodel.OAuthAppConfig,
	input model.OAuthAppConfigInput,
) (sharedmodel.OAuthAppConfig, error) {
	var cfg sharedmodel.OAuthAppConfig
	if existing != nil {
		cfg = *existing
	}
	if rawSecret := strings.TrimSpace(input.AppSecret); rawSecret != "" {
		cipherText, err := u.registry.Cipher().Encrypt(rawSecret)
		if err != nil {
			return sharedmodel.OAuthAppConfig{}, model.NewError(model.ErrorInternal, "OAUTH_SECRET_ENCRYPT_FAILED", "加密应用密钥失败")
		}
		cfg.SecretCipher = cipherText
		cfg.SecretMasked = oauthx.MaskSecret(rawSecret)
	}
	if cfg.SecretCipher == "" {
		return sharedmodel.OAuthAppConfig{}, model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "AppSecret 不能为空")
	}
	if input.RedirectURI != nil {
		cfg.RedirectURI = strings.TrimSpace(*input.RedirectURI)
	}
	if appType == sharedmodel.OAuthAppTypeWeb || appType == sharedmodel.OAuthAppTypeMP {
		if err := validateRedirectURI(cfg.RedirectURI); err != nil {
			return sharedmodel.OAuthAppConfig{}, err
		}
	}
	if input.Scopes != nil {
		cleaned := make([]string, 0, len(input.Scopes))
		for _, s := range input.Scopes {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				cleaned = append(cleaned, trimmed)
			}
		}
		cfg.Scopes = cleaned
	}
	if input.MPAuthScope != nil {
		scope := strings.TrimSpace(*input.MPAuthScope)
		if scope != "" && !sharedmodel.IsValidWeChatMPScope(scope) {
			return sharedmodel.OAuthAppConfig{}, model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "微信公众号授权模式仅支持 snsapi_userinfo 或 snsapi_base")
		}
		cfg.MPAuthScope = scope
	}
	if provider == sharedmodel.OAuthProviderWeChat && appType == sharedmodel.OAuthAppTypeMP && cfg.MPAuthScope == "" {
		cfg.MPAuthScope = sharedmodel.OAuthWeChatMPScopeUserInfo
	}
	if input.UnionIDEnabled != nil {
		cfg.UnionIDEnabled = input.UnionIDEnabled
	} else if provider == sharedmodel.OAuthProviderQQ && cfg.UnionIDEnabled == nil {
		defaultEnabled := true
		cfg.UnionIDEnabled = &defaultEnabled
	}
	return cfg, nil
}

// validateRedirectURI 校验网页扫码与公众号 H5 必填的回调地址格式（支持 {product_key} 及 url_vars 变量占位符）。
func validateRedirectURI(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "网站扫码与公众号 H5 应用必须配置回调地址 redirectUri")
	}
	if err := conf.ValidateURLTemplateSyntax(raw); err != nil {
		return model.NewError(model.ErrorInvalid, "INVALID_REQUEST", "redirectUri 必须为合法的 http/https 地址或以 {变量名} 开头的模板地址")
	}
	return nil
}
