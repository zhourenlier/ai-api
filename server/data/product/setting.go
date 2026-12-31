package product

import (
	"context"
	"encoding/json"

	"project.com/data/product/ent"
	"project.com/data/product/ent/setting"
	sharedmodel "project.com/model"
)

// SettingProvider 负责单个产品子库 settings 表中产品级键值配置的读取与保存。
type SettingProvider struct {
	client *ent.Client
}

// getJSONSetting 读取 settings 表指定键的 JSONB 配置；缺失时返回默认值，解析后执行领域归一。
func getJSONSetting[T any](
	ctx context.Context,
	client *ent.Client,
	key string,
	defaultFn func() T,
	normalizeFn func(T) T,
) (T, error) {
	item, err := client.Setting.Get(ctx, key)
	if err != nil {
		if ent.IsNotFound(err) {
			return defaultFn(), nil
		}
		var zero T
		return zero, err
	}
	return decodeJSONSetting(item.Value, defaultFn, normalizeFn), nil
}

// decodeJSONSetting 将 JSONB map 解码为强类型配置结构体，缺失字段保留安全默认值。
func decodeJSONSetting[T any](raw map[string]any, defaultFn func() T, normalizeFn func(T) T) T {
	result := defaultFn()
	if len(raw) == 0 {
		return result
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return result
	}
	_ = json.Unmarshal(encoded, &result)
	return normalizeFn(result)
}

// saveJSONSetting 幂等写入或更新 settings 表指定键的 JSONB 负载。
func saveJSONSetting(ctx context.Context, client *ent.Client, key string, payload map[string]any, updatedBy *int) error {
	builder := client.Setting.Create().
		SetID(key).
		SetValue(payload)
	if updatedBy != nil && *updatedBy > 0 {
		builder.SetUpdatedBy(*updatedBy)
	}
	return builder.
		OnConflictColumns(setting.FieldID).
		UpdateNewValues().
		Exec(ctx)
}

// GetAuth 读取当前产品子库的认证与注册开关配置；记录缺失时返回默认开启配置。
func (p *SettingProvider) GetAuth(ctx context.Context) (sharedmodel.AuthSetting, error) {
	return getJSONSetting(ctx, p.client, sharedmodel.SettingKeyAuth, sharedmodel.DefaultAuthSetting, sharedmodel.NormalizeAuthSetting)
}

// SaveAuth 幂等写入或更新当前产品子库的认证与注册开关配置。
func (p *SettingProvider) SaveAuth(ctx context.Context, value sharedmodel.AuthSetting, updatedBy *int) (sharedmodel.AuthSetting, error) {
	normalized := sharedmodel.NormalizeAuthSetting(value)
	if err := saveJSONSetting(ctx, p.client, sharedmodel.SettingKeyAuth, encodeAuthSetting(normalized), updatedBy); err != nil {
		return sharedmodel.AuthSetting{}, err
	}
	return normalized, nil
}

// EnsureDefaultAuth 在建库或迁移时幂等写入默认的 auth 配置行，已存在时保持原值不变。
func (p *SettingProvider) EnsureDefaultAuth(ctx context.Context) error {
	return ensureDefaultAuthSettingOnClient(ctx, p.client)
}

// ensureDefaultAuthSettingOnClient 在指定 Ent 客户端上幂等写入默认 auth 配置，供 Provisioner 调用。
func ensureDefaultAuthSettingOnClient(ctx context.Context, client *ent.Client) error {
	payload := encodeAuthSetting(sharedmodel.DefaultAuthSetting())
	return client.Setting.Create().
		SetID(sharedmodel.SettingKeyAuth).
		SetValue(payload).
		OnConflictColumns(setting.FieldID).
		Ignore().
		Exec(ctx)
}

// encodeAuthSetting 将强类型 AuthSetting 转为 JSON map 存入 PostgreSQL jsonb 列。
func encodeAuthSetting(value sharedmodel.AuthSetting) map[string]any {
	return map[string]any{
		"password_register_enabled": value.PasswordRegisterEnabled,
		"password_login_enabled":    value.PasswordLoginEnabled,
		"max_devices":               value.MaxDevices,
	}
}

// GetPaymentCallback 读取当前产品子库的全局统一支付/退款异步回调配置，缺失时返回关闭态默认配置。
func (p *SettingProvider) GetPaymentCallback(ctx context.Context) (sharedmodel.PaymentCallbackSetting, error) {
	return getJSONSetting(ctx, p.client, sharedmodel.SettingKeyPaymentCallback, sharedmodel.DefaultPaymentCallbackSetting, sharedmodel.NormalizePaymentCallbackSetting)
}

// SavePaymentCallback 幂等写入或更新当前产品子库的全局统一支付/退款异步回调配置。
func (p *SettingProvider) SavePaymentCallback(ctx context.Context, value sharedmodel.PaymentCallbackSetting, updatedBy *int) (sharedmodel.PaymentCallbackSetting, error) {
	normalized := sharedmodel.NormalizePaymentCallbackSetting(value)
	payload := map[string]any{
		"enabled":     normalized.Enabled,
		"notify_url":  normalized.NotifyURL,
		"sign_secret": normalized.SignSecret,
	}
	if err := saveJSONSetting(ctx, p.client, sharedmodel.SettingKeyPaymentCallback, payload, updatedBy); err != nil {
		return sharedmodel.PaymentCallbackSetting{}, err
	}
	return normalized, nil
}

// GetPaymentChannels 读取当前产品子库的支付渠道默认收单账号与收银台模板设置，缺失时返回默认配置。
func (p *SettingProvider) GetPaymentChannels(ctx context.Context) (sharedmodel.PaymentChannelsSetting, error) {
	return getJSONSetting(ctx, p.client, sharedmodel.SettingKeyPaymentChannels, sharedmodel.DefaultPaymentChannelsSetting, sharedmodel.NormalizePaymentChannelsSetting)
}

// SavePaymentChannels 幂等写入或更新当前产品子库的支付渠道默认配置。
func (p *SettingProvider) SavePaymentChannels(ctx context.Context, value sharedmodel.PaymentChannelsSetting, updatedBy *int) (sharedmodel.PaymentChannelsSetting, error) {
	normalized := sharedmodel.NormalizePaymentChannelsSetting(value)
	payload := map[string]any{
		"checkout_url_template": normalized.CheckoutURLTemplate,
		"alipay": map[string]any{
			"enabled":              normalized.Alipay.Enabled,
			"default_account_code": normalized.Alipay.DefaultAccountCode,
			"notify_url_template":  normalized.Alipay.NotifyURLTemplate,
		},
		"wechat": map[string]any{
			"enabled":              normalized.Wechat.Enabled,
			"default_account_code": normalized.Wechat.DefaultAccountCode,
			"notify_url_template":  normalized.Wechat.NotifyURLTemplate,
		},
	}
	if err := saveJSONSetting(ctx, p.client, sharedmodel.SettingKeyPaymentChannels, payload, updatedBy); err != nil {
		return sharedmodel.PaymentChannelsSetting{}, err
	}
	return normalized, nil
}

// GetPoints 读取当前产品子库的活动积分持有上限与有效天数配置，缺失时返回默认值。
func (p *SettingProvider) GetPoints(ctx context.Context) (sharedmodel.PointsSetting, error) {
	return getJSONSetting(ctx, p.client, sharedmodel.SettingKeyPoints, sharedmodel.DefaultPointsSetting, sharedmodel.NormalizePointsSetting)
}

// SavePoints 幂等写入或更新当前产品子库的活动积分持有上限与有效天数配置。
func (p *SettingProvider) SavePoints(ctx context.Context, value sharedmodel.PointsSetting, updatedBy *int) (sharedmodel.PointsSetting, error) {
	normalized := sharedmodel.NormalizePointsSetting(value)
	payload := map[string]any{
		"activity_max_points":  normalized.ActivityMaxPoints.String(),
		"activity_expire_days": normalized.ActivityExpireDays,
	}
	if err := saveJSONSetting(ctx, p.client, sharedmodel.SettingKeyPoints, payload, updatedBy); err != nil {
		return sharedmodel.PointsSetting{}, err
	}
	return normalized, nil
}

// GetSMS 读取当前产品子库的短信签名与场景模板覆盖配置，缺失时返回空覆盖配置。
func (p *SettingProvider) GetSMS(ctx context.Context) (sharedmodel.SMSSetting, error) {
	return getJSONSetting(ctx, p.client, sharedmodel.SettingKeySMS, sharedmodel.DefaultSMSSetting, sharedmodel.NormalizeSMSSetting)
}

// SaveSMS 幂等写入或更新当前产品子库的短信签名与场景模板覆盖配置。
func (p *SettingProvider) SaveSMS(ctx context.Context, value sharedmodel.SMSSetting, updatedBy *int) (sharedmodel.SMSSetting, error) {
	normalized := sharedmodel.NormalizeSMSSetting(value)
	payload := map[string]any{
		"sign_name": normalized.SignName,
		"scenes": map[string]any{
			"login": map[string]any{
				"template_id": normalized.Scenes.Login.TemplateID,
				"sign_name":   normalized.Scenes.Login.SignName,
			},
			"bind": map[string]any{
				"template_id": normalized.Scenes.Bind.TemplateID,
				"sign_name":   normalized.Scenes.Bind.SignName,
			},
		},
	}
	if err := saveJSONSetting(ctx, p.client, sharedmodel.SettingKeySMS, payload, updatedBy); err != nil {
		return sharedmodel.SMSSetting{}, err
	}
	return normalized, nil
}
