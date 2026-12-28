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

// GetAuth 读取当前产品子库的认证与注册开关配置；记录缺失时返回默认开启配置。
func (p *SettingProvider) GetAuth(ctx context.Context) (sharedmodel.AuthSetting, error) {
	item, err := p.client.Setting.Get(ctx, sharedmodel.SettingKeyAuth)
	if err != nil {
		if ent.IsNotFound(err) {
			return sharedmodel.DefaultAuthSetting(), nil
		}
		return sharedmodel.AuthSetting{}, err
	}
	return decodeAuthSetting(item.Value), nil
}

// SaveAuth 幂等写入或更新当前产品子库的认证与注册开关配置。
func (p *SettingProvider) SaveAuth(ctx context.Context, value sharedmodel.AuthSetting, updatedBy *int) (sharedmodel.AuthSetting, error) {
	normalized := sharedmodel.NormalizeAuthSetting(value)
	payload := encodeAuthSetting(normalized)
	builder := p.client.Setting.Create().
		SetID(sharedmodel.SettingKeyAuth).
		SetValue(payload)
	if updatedBy != nil && *updatedBy > 0 {
		builder.SetUpdatedBy(*updatedBy)
	}
	err := builder.
		OnConflictColumns(setting.FieldID).
		UpdateNewValues().
		Exec(ctx)
	if err != nil {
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

// decodeAuthSetting 从 jsonb map 解析 AuthSetting，缺失字段自动填充安全默认值。
func decodeAuthSetting(raw map[string]any) sharedmodel.AuthSetting {
	result := sharedmodel.DefaultAuthSetting()
	if len(raw) == 0 {
		return result
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return result
	}
	_ = json.Unmarshal(encoded, &result)
	return sharedmodel.NormalizeAuthSetting(result)
}

// GetPaymentCallback 读取当前产品子库的全局统一支付/退款异步回调配置，缺失时返回关闭态默认配置。
func (p *SettingProvider) GetPaymentCallback(ctx context.Context) (sharedmodel.PaymentCallbackSetting, error) {
	item, err := p.client.Setting.Get(ctx, sharedmodel.SettingKeyPaymentCallback)
	if err != nil {
		if ent.IsNotFound(err) {
			return sharedmodel.DefaultPaymentCallbackSetting(), nil
		}
		return sharedmodel.PaymentCallbackSetting{}, err
	}
	return decodePaymentCallbackSetting(item.Value), nil
}

// SavePaymentCallback 幂等写入或更新当前产品子库的全局统一支付/退款异步回调配置。
func (p *SettingProvider) SavePaymentCallback(ctx context.Context, value sharedmodel.PaymentCallbackSetting, updatedBy *int) (sharedmodel.PaymentCallbackSetting, error) {
	normalized := sharedmodel.NormalizePaymentCallbackSetting(value)
	payload := map[string]any{
		"enabled":     normalized.Enabled,
		"notify_url":  normalized.NotifyURL,
		"sign_secret": normalized.SignSecret,
	}
	builder := p.client.Setting.Create().
		SetID(sharedmodel.SettingKeyPaymentCallback).
		SetValue(payload)
	if updatedBy != nil && *updatedBy > 0 {
		builder.SetUpdatedBy(*updatedBy)
	}
	err := builder.
		OnConflictColumns(setting.FieldID).
		UpdateNewValues().
		Exec(ctx)
	if err != nil {
		return sharedmodel.PaymentCallbackSetting{}, err
	}
	return normalized, nil
}

// decodePaymentCallbackSetting 将 settings.value JSONB 解码为全局支付/退款回调配置结构体。
func decodePaymentCallbackSetting(raw map[string]any) sharedmodel.PaymentCallbackSetting {
	result := sharedmodel.DefaultPaymentCallbackSetting()
	if len(raw) == 0 {
		return result
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return result
	}
	_ = json.Unmarshal(encoded, &result)
	return sharedmodel.NormalizePaymentCallbackSetting(result)
}

// GetPaymentChannels 读取当前产品子库的支付渠道默认收单账号与收银台模板设置，缺失时返回默认配置。
func (p *SettingProvider) GetPaymentChannels(ctx context.Context) (sharedmodel.PaymentChannelsSetting, error) {
	item, err := p.client.Setting.Get(ctx, sharedmodel.SettingKeyPaymentChannels)
	if err != nil {
		if ent.IsNotFound(err) {
			return sharedmodel.DefaultPaymentChannelsSetting(), nil
		}
		return sharedmodel.PaymentChannelsSetting{}, err
	}
	return decodePaymentChannelsSetting(item.Value), nil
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
	builder := p.client.Setting.Create().
		SetID(sharedmodel.SettingKeyPaymentChannels).
		SetValue(payload)
	if updatedBy != nil && *updatedBy > 0 {
		builder.SetUpdatedBy(*updatedBy)
	}
	err := builder.
		OnConflictColumns(setting.FieldID).
		UpdateNewValues().
		Exec(ctx)
	if err != nil {
		return sharedmodel.PaymentChannelsSetting{}, err
	}
	return normalized, nil
}

// decodePaymentChannelsSetting 从 jsonb map 解析产品支付渠道设置，缺失字段自动填充默认值。
func decodePaymentChannelsSetting(raw map[string]any) sharedmodel.PaymentChannelsSetting {
	result := sharedmodel.DefaultPaymentChannelsSetting()
	if len(raw) == 0 {
		return result
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return result
	}
	_ = json.Unmarshal(encoded, &result)
	return sharedmodel.NormalizePaymentChannelsSetting(result)
}
