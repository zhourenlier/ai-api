package biz

import (
	"context"
	"strings"
	"time"

	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

// SMSUsecase 负责管理端查询产品短信发送流水以及查看/更新产品级短信签名与场景模板覆盖。
type SMSUsecase struct {
	repo  repository.SMSRepository
	cfg   *conf.Configs
	cache *redisx.Cache
}

// NewSMSUsecase 创建管理端短信记录与产品级短信覆盖设置业务用例。
func NewSMSUsecase(repo repository.SMSRepository, cfg *conf.Configs, cache *redisx.Cache) *SMSUsecase {
	return &SMSUsecase{repo: repo, cfg: cfg, cache: cache}
}

// ListLogs 校验筛选参数后分页查询指定产品的短信发送流水，并对响应手机号强制执行脱敏处理。
func (u *SMSUsecase) ListLogs(ctx context.Context, productID int, filter model.SMSSendLogFilter, page model.Page) ([]model.SMSSendLog, int, error) {
	if err := validateSMSSendLogFilter(&filter); err != nil {
		return nil, 0, err
	}
	records, total, err := u.repo.ListLogs(ctx, productID, filter, page)
	if err != nil {
		return nil, 0, err
	}
	items := make([]model.SMSSendLog, 0, len(records))
	for _, rec := range records {
		maskedPhone := rec.Phone
		if masked := sharedmodel.MaskPhone(&rec.Phone); masked != nil {
			maskedPhone = *masked
		}
		items = append(items, model.SMSSendLog{
			ID:                rec.ID,
			MessageID:         rec.MessageID,
			CorrelationID:     rec.CorrelationID,
			Phone:             maskedPhone,
			Scene:             rec.Scene,
			Provider:          rec.Provider,
			SignName:          rec.SignName,
			TemplateID:        rec.TemplateID,
			Status:            rec.Status,
			RetryCount:        rec.RetryCount,
			DurationMS:        rec.DurationMS,
			ProviderRequestID: rec.ProviderRequestID,
			ProviderSerialNo:  rec.ProviderSerialNo,
			ErrorCode:         rec.ErrorCode,
			ErrorMessage:      rec.ErrorMessage,
			CreatedAt:         rec.CreatedAt,
		})
	}
	return items, total, nil
}

// GetSetting 读取当前产品短信覆盖配置，并拼装全局只读默认配置与实时合并后的生效视图（严禁暴露 AK/SK）。
func (u *SMSUsecase) GetSetting(ctx context.Context, productID int) (model.ProductSMSSettingDetail, error) {
	productSetting, err := u.repo.GetSMSSetting(ctx, productID)
	if err != nil {
		return model.ProductSMSSettingDetail{}, err
	}
	return u.buildSettingDetail(productSetting), nil
}

// UpdateSetting 校验并保存产品级短信签名与场景模板覆盖，写后立即清理并延迟双删对应产品的 Redis 缓存。
func (u *SMSUsecase) UpdateSetting(ctx context.Context, productID int, input model.ProductSMSSetting, operatorID int) (model.ProductSMSSettingDetail, error) {
	normalized := sharedmodel.NormalizeSMSSetting(input)
	if msg := sharedmodel.ValidateSMSSetting(normalized); msg != "" {
		return model.ProductSMSSettingDetail{}, model.NewError(model.ErrorInvalid, "INVALID_SETTING", msg)
	}
	var updatedBy *int
	if operatorID > 0 {
		updatedBy = &operatorID
	}
	saved, err := u.repo.SaveSMSSetting(ctx, productID, normalized, updatedBy)
	if err != nil {
		return model.ProductSMSSettingDetail{}, err
	}
	if u.cache != nil {
		cacheKey := rediskeys.ProductSetting(productID, sharedmodel.SettingKeySMS)
		_ = u.cache.DeleteDetached(ctx, 2*time.Second, cacheKey)
		go deleteSettingCacheDelayed(u.cache, cacheKey)
	}
	return u.buildSettingDetail(saved), nil
}

// buildSettingDetail 将产品覆盖配置与全局 SMS 配置合并为完整详情视图，确保全局凭证永不外泄。
func (u *SMSUsecase) buildSettingDetail(productSetting model.ProductSMSSetting) model.ProductSMSSettingDetail {
	var smsCfg conf.SMS
	if u.cfg != nil {
		smsCfg = u.cfg.SMS
	}
	provider := strings.TrimSpace(smsCfg.Provider)
	if provider == "" {
		provider = conf.SMSProviderLog
	}
	loginSign, loginTpl := sharedmodel.ResolveSMSSignAndTemplate(
		smsCfg.SignName,
		smsCfg.Scenes.Login.SignName,
		smsCfg.Scenes.Login.TemplateID,
		productSetting,
		sharedmodel.SmsSceneLogin,
	)
	bindSign, bindTpl := sharedmodel.ResolveSMSSignAndTemplate(
		smsCfg.SignName,
		smsCfg.Scenes.Bind.SignName,
		smsCfg.Scenes.Bind.TemplateID,
		productSetting,
		sharedmodel.SmsSceneBind,
	)
	return model.ProductSMSSettingDetail{
		Product: sharedmodel.NormalizeSMSSetting(productSetting),
		Global: model.GlobalSMSDefaultsView{
			Provider: provider,
			SignName: smsCfg.SignName,
			Scenes: model.ProductSMSScenesSetting{
				Login: model.ProductSMSSceneSetting{
					TemplateID: smsCfg.Scenes.Login.TemplateID,
					SignName:   smsCfg.Scenes.Login.SignName,
				},
				Bind: model.ProductSMSSceneSetting{
					TemplateID: smsCfg.Scenes.Bind.TemplateID,
					SignName:   smsCfg.Scenes.Bind.SignName,
				},
			},
		},
		Effective: model.EffectiveSMSScenesView{
			Login: model.EffectiveSMSSceneView{SignName: loginSign, TemplateID: loginTpl},
			Bind:  model.EffectiveSMSSceneView{SignName: bindSign, TemplateID: bindTpl},
		},
	}
}

// validateSMSSendLogFilter 清洗并校验短信发送流水筛选参数中的枚举值与时间区间边界。
func validateSMSSendLogFilter(filter *model.SMSSendLogFilter) error {
	filter.Phone = strings.TrimSpace(filter.Phone)
	filter.MessageID = strings.TrimSpace(filter.MessageID)
	if scene := strings.ToLower(strings.TrimSpace(filter.Scene)); scene != "" {
		if !sharedmodel.IsValidSmsScene(scene) {
			return model.NewError(model.ErrorInvalid, "INVALID_SMS_SCENE", "不支持的短信业务场景，仅支持 login 或 bind")
		}
		filter.Scene = scene
	}
	if filter.Status != nil && !sharedmodel.IsValidSMSSendStatus(*filter.Status) {
		return model.NewError(model.ErrorInvalid, "INVALID_SMS_STATUS", "不支持的短信发送状态，仅支持 1/2/3")
	}
	if provider := strings.ToLower(strings.TrimSpace(filter.Provider)); provider != "" {
		if !sharedmodel.IsValidSMSProvider(provider) {
			return model.NewError(model.ErrorInvalid, "INVALID_SMS_PROVIDER", "不支持的短信通道类型，仅支持 log/aliyun/tencent")
		}
		filter.Provider = provider
	}
	if filter.StartAt != nil && filter.EndAt != nil && filter.StartAt.After(*filter.EndAt) {
		return model.NewError(model.ErrorInvalid, "INVALID_DATE", "startAt 不能晚于 endAt")
	}
	return nil
}
