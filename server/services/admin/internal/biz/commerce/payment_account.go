package commerce

import (
	"context"
	"strings"

	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/paygateway"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	commercerepo "project.com/services/admin/internal/repository/commerce"
	"project.com/services/admin/model"
)

// PaymentAccountUsecase 承载管理端全局支付账号池（AES-GCM 加密/脱敏与级联缓存失效）及产品支付渠道配置用例。
type PaymentAccountUsecase struct {
	repo   commercerepo.PaymentAccountRepository
	config *conf.Configs
	cipher *paygateway.SecretCipher
	cache  *redisx.Cache
}

// NewPaymentAccountUsecase 创建管理端支付账号与产品渠道配置业务用例。
func NewPaymentAccountUsecase(
	repo commercerepo.PaymentAccountRepository,
	config *conf.Configs,
	cipher *paygateway.SecretCipher,
	cache *redisx.Cache,
) *PaymentAccountUsecase {
	return &PaymentAccountUsecase{repo: repo, config: config, cipher: cipher, cache: cache}
}

// ListAccounts 分页查询主库全局支付账号列表（返回全脱敏视图）。
func (u *PaymentAccountUsecase) ListAccounts(ctx context.Context, filter model.AdminPaymentAccountListFilter, page model.Page) ([]model.AdminPaymentAccount, int, error) {
	items, total, err := u.repo.ListAccounts(ctx, filter, page.Normalize())
	if err != nil {
		return nil, 0, err
	}
	views := make([]model.AdminPaymentAccount, 0, len(items))
	for _, item := range items {
		views = append(views, u.toView(item))
	}
	return views, total, nil
}

// ListEnabledOptions 查询启用中的支付账号轻量选项，供产品渠道与套餐配置页下拉使用。
func (u *PaymentAccountUsecase) ListEnabledOptions(ctx context.Context, provider int) ([]model.AdminPaymentAccountOption, error) {
	return u.repo.ListEnabledOptions(ctx, provider)
}

// CreateAccount 校验并加密落库一条新的全局支付账号记录。
func (u *PaymentAccountUsecase) CreateAccount(ctx context.Context, input model.AdminPaymentAccountSaveInput) (model.AdminPaymentAccount, error) {
	if err := validateAccountInput(input, true); err != nil {
		return model.AdminPaymentAccount{}, err
	}
	cfg, err := u.buildEncryptedConfig(sharedmodel.PaymentAccountConfig{}, input)
	if err != nil {
		return model.AdminPaymentAccount{}, model.NewError(model.ErrorInternal, "ENCRYPT_SECRET_FAILED", "加密支付凭证失败")
	}
	created, err := u.repo.CreateAccount(ctx, model.AdminPaymentAccountWrite{
		Provider:  input.Provider,
		Code:      strings.TrimSpace(input.Code),
		Name:      strings.TrimSpace(input.Name),
		MchID:     strings.TrimSpace(input.MchID),
		AppID:     strings.TrimSpace(input.AppID),
		SignMode:  input.SignMode,
		IsSandbox: input.IsSandbox,
		Config:    cfg,
		Status:    input.Status,
		Remark:    strings.TrimSpace(input.Remark),
	})
	if err != nil {
		return model.AdminPaymentAccount{}, err
	}
	u.evictAccountCache(ctx, created.ID, created.Code)
	return u.toView(created), nil
}

// UpdateAccount 更新指定 ID 的全局支付账号（留空密钥字段自动保留原密文）并级联失效缓存。
func (u *PaymentAccountUsecase) UpdateAccount(ctx context.Context, id int, input model.AdminPaymentAccountSaveInput) (model.AdminPaymentAccount, error) {
	if id <= 0 {
		return model.AdminPaymentAccount{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "支付账号 ID 必须为正整数")
	}
	existing, err := u.repo.GetAccountByID(ctx, id)
	if err != nil {
		return model.AdminPaymentAccount{}, err
	}
	input.Provider = existing.Provider
	input.Code = existing.Code
	if err := validateAccountInput(input, false); err != nil {
		return model.AdminPaymentAccount{}, err
	}
	cfg, err := u.buildEncryptedConfig(existing.Config, input)
	if err != nil {
		return model.AdminPaymentAccount{}, model.NewError(model.ErrorInternal, "ENCRYPT_SECRET_FAILED", "加密支付凭证失败")
	}
	updated, err := u.repo.UpdateAccount(ctx, id, model.AdminPaymentAccountWrite{
		Provider:  existing.Provider,
		Code:      existing.Code,
		Name:      strings.TrimSpace(input.Name),
		MchID:     strings.TrimSpace(input.MchID),
		AppID:     strings.TrimSpace(input.AppID),
		SignMode:  input.SignMode,
		IsSandbox: input.IsSandbox,
		Config:    cfg,
		Status:    input.Status,
		Remark:    strings.TrimSpace(input.Remark),
	})
	if err != nil {
		return model.AdminPaymentAccount{}, err
	}
	u.evictAccountCache(ctx, updated.ID, updated.Code)
	return u.toView(updated), nil
}

// DeleteAccount 删除指定 ID 的全局支付账号并级联失效 Redis 缓存。
func (u *PaymentAccountUsecase) DeleteAccount(ctx context.Context, id int) error {
	if id <= 0 {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "支付账号 ID 必须为正整数")
	}
	existing, err := u.repo.GetAccountByID(ctx, id)
	if err != nil {
		return err
	}
	if err = u.repo.DeleteAccount(ctx, id); err != nil {
		return err
	}
	u.evictAccountCache(ctx, existing.ID, existing.Code)
	return nil
}

// GetProductPaymentChannels 读取当前产品的支付渠道设置并返回渲染后的收银台与回调地址预览。
func (u *PaymentAccountUsecase) GetProductPaymentChannels(ctx context.Context, productID int, productKey string) (model.AdminProductPaymentChannelsView, error) {
	setting, err := u.repo.GetProductPaymentChannels(ctx, productID)
	if err != nil {
		return model.AdminProductPaymentChannelsView{}, err
	}
	return u.buildProductChannelsView(setting, productKey), nil
}

// UpdateProductPaymentChannels 校验并保存当前产品的支付渠道默认收单账号与模板配置。
func (u *PaymentAccountUsecase) UpdateProductPaymentChannels(
	ctx context.Context,
	productID int,
	productKey string,
	setting sharedmodel.PaymentChannelsSetting,
	updatedBy *int,
) (model.AdminProductPaymentChannelsView, error) {
	if msg := sharedmodel.ValidatePaymentChannelsSetting(setting); msg != "" {
		return model.AdminProductPaymentChannelsView{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", msg)
	}
	normalized := sharedmodel.NormalizePaymentChannelsSetting(setting)
	if normalized.Alipay.Enabled && normalized.Alipay.DefaultAccountCode != "" {
		acc, err := u.repo.GetAccountByCode(ctx, normalized.Alipay.DefaultAccountCode)
		if err != nil {
			return model.AdminProductPaymentChannelsView{}, model.NewError(model.ErrorInvalid, "PAYMENT_ACCOUNT_NOT_FOUND", "选中的支付宝默认收单账号不存在")
		}
		if acc.Provider != sharedmodel.PayChannelAlipay || acc.Status != sharedmodel.PaymentAccountStatusEnabled {
			return model.AdminProductPaymentChannelsView{}, model.NewError(model.ErrorInvalid, "PAYMENT_ACCOUNT_INVALID", "选中的支付宝默认收单账号未启用或渠道不匹配")
		}
	}
	if normalized.Wechat.Enabled && normalized.Wechat.DefaultAccountCode != "" {
		acc, err := u.repo.GetAccountByCode(ctx, normalized.Wechat.DefaultAccountCode)
		if err != nil {
			return model.AdminProductPaymentChannelsView{}, model.NewError(model.ErrorInvalid, "PAYMENT_ACCOUNT_NOT_FOUND", "选中的微信默认收单账号不存在")
		}
		if acc.Provider != sharedmodel.PayChannelWechat || acc.Status != sharedmodel.PaymentAccountStatusEnabled {
			return model.AdminProductPaymentChannelsView{}, model.NewError(model.ErrorInvalid, "PAYMENT_ACCOUNT_INVALID", "选中的微信默认收单账号未启用或渠道不匹配")
		}
	}
	saved, err := u.repo.SaveProductPaymentChannels(ctx, productID, normalized, updatedBy)
	if err != nil {
		return model.AdminProductPaymentChannelsView{}, err
	}
	if u.cache != nil {
		_ = u.cache.Delete(ctx, rediskeys.PaymentChannelsSetting(productID))
	}
	return u.buildProductChannelsView(saved, productKey), nil
}

// buildEncryptedConfig 合并新提交的明文密钥并加密落库，留空或掩码值保留原有密文。
func (u *PaymentAccountUsecase) buildEncryptedConfig(existing sharedmodel.PaymentAccountConfig, input model.AdminPaymentAccountSaveInput) (sharedmodel.PaymentAccountConfig, error) {
	out := existing
	out.WechatSerialNo = strings.TrimSpace(input.WechatSerialNo)
	out.WechatPublicKeyID = strings.TrimSpace(input.WechatPublicKeyID)
	out.WechatAppIDs = input.WechatAppIDs
	out.NotifyURLOverride = strings.TrimSpace(input.NotifyURLOverride)
	encryptOrKeep := func(plain, current string) (string, error) {
		trimmed := strings.TrimSpace(plain)
		if trimmed == "" || sharedmodel.IsMaskedSignSecret(trimmed) {
			return current, nil
		}
		return u.cipher.Encrypt(trimmed)
	}
	var err error
	if out.PrivateKeyEnc, err = encryptOrKeep(input.PrivateKey, out.PrivateKeyEnc); err != nil {
		return out, err
	}
	if out.AlipayPublicKeyEnc, err = encryptOrKeep(input.AlipayPublicKey, out.AlipayPublicKeyEnc); err != nil {
		return out, err
	}
	if out.AppCertEnc, err = encryptOrKeep(input.AppCert, out.AppCertEnc); err != nil {
		return out, err
	}
	if out.AlipayPublicCertEnc, err = encryptOrKeep(input.AlipayPublicCert, out.AlipayPublicCertEnc); err != nil {
		return out, err
	}
	if out.AlipayRootCertEnc, err = encryptOrKeep(input.AlipayRootCert, out.AlipayRootCertEnc); err != nil {
		return out, err
	}
	if out.WechatAPIV3KeyEnc, err = encryptOrKeep(input.WechatAPIV3Key, out.WechatAPIV3KeyEnc); err != nil {
		return out, err
	}
	if out.WechatPublicKeyEnc, err = encryptOrKeep(input.WechatPublicKey, out.WechatPublicKeyEnc); err != nil {
		return out, err
	}
	if out.WechatPlatformCert, err = encryptOrKeep(input.WechatPlatformCert, out.WechatPlatformCert); err != nil {
		return out, err
	}
	if out.WechatMPSecretEnc, err = encryptOrKeep(input.WechatMPSecret, out.WechatMPSecretEnc); err != nil {
		return out, err
	}
	if out.WechatMiniAppSecretEnc, err = encryptOrKeep(input.WechatMiniAppSecret, out.WechatMiniAppSecretEnc); err != nil {
		return out, err
	}
	return out, nil
}

// validateAccountInput 校验全局支付账号必填字段、编码格式与签名模式合法性。
func validateAccountInput(input model.AdminPaymentAccountSaveInput, creating bool) error {
	if !sharedmodel.IsValidPaymentProvider(input.Provider) {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "支付渠道仅支持支付宝(3)或微信支付(2)")
	}
	if creating && !sharedmodel.IsValidPaymentAccountCode(input.Code) {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "账号编码须为 2~64 位字母、数字、下划线或短横线")
	}
	if strings.TrimSpace(input.Name) == "" || len([]rune(strings.TrimSpace(input.Name))) > 100 {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "账号名称不能为空且不超过 100 字")
	}
	if !sharedmodel.IsValidPaymentSignMode(input.SignMode) {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "签名模式仅支持 1=普通公钥 或 2=公钥证书")
	}
	if !sharedmodel.IsValidPaymentAccountStatus(input.Status) {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "账号状态仅支持 0=停用 或 1=启用")
	}
	if input.Provider == sharedmodel.PayChannelAlipay && strings.TrimSpace(input.AppID) == "" {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "支付宝账号必须填写 appId")
	}
	if creating && input.Provider == sharedmodel.PayChannelAlipay && strings.TrimSpace(input.PrivateKey) == "" {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "新增支付宝账号必须填写应用私钥")
	}
	if input.Provider == sharedmodel.PayChannelWechat {
		if strings.TrimSpace(input.MchID) == "" || strings.TrimSpace(input.AppID) == "" {
			return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "微信支付账号必须填写商户号 mchId 与默认 appId")
		}
		if creating && (strings.TrimSpace(input.PrivateKey) == "" || strings.TrimSpace(input.WechatSerialNo) == "" || strings.TrimSpace(input.WechatAPIV3Key) == "") {
			return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "新增微信支付账号必须填写商户私钥、证书序列号与 32 位 APIv3 密钥")
		}
		if v3 := strings.TrimSpace(input.WechatAPIV3Key); v3 != "" && !sharedmodel.IsMaskedSignSecret(v3) && len(v3) != 32 {
			return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "微信 APIv3 密钥必须为 32 位字符")
		}
	}
	return nil
}

// toView 将主库支付账号记录转为完全脱敏的管理后台展示模型。
func (u *PaymentAccountUsecase) toView(item *model.AdminPaymentAccountRecord) model.AdminPaymentAccount {
	providerName := "alipay"
	if item.Provider == sharedmodel.PayChannelWechat {
		providerName = "wechat"
	}
	tpl := item.Config.NotifyURLOverride
	if strings.TrimSpace(tpl) == "" {
		tpl = "{common_url}/webhooks/" + providerName + "/notify/" + item.Code
	}
	return model.AdminPaymentAccount{
		ID:                     item.ID,
		Provider:               item.Provider,
		Code:                   item.Code,
		Name:                   item.Name,
		MchID:                  item.MchID,
		AppID:                  item.AppID,
		SignMode:               item.SignMode,
		IsSandbox:              item.IsSandbox,
		Status:                 item.Status,
		Remark:                 item.Remark,
		HasPrivateKey:          strings.TrimSpace(item.Config.PrivateKeyEnc) != "",
		HasAlipayPublicKey:     strings.TrimSpace(item.Config.AlipayPublicKeyEnc) != "",
		HasAppCert:             strings.TrimSpace(item.Config.AppCertEnc) != "",
		HasAlipayPublicCert:    strings.TrimSpace(item.Config.AlipayPublicCertEnc) != "",
		HasAlipayRootCert:      strings.TrimSpace(item.Config.AlipayRootCertEnc) != "",
		HasWechatAPIV3Key:      strings.TrimSpace(item.Config.WechatAPIV3KeyEnc) != "",
		WechatSerialNo:         item.Config.WechatSerialNo,
		WechatPublicKeyID:      item.Config.WechatPublicKeyID,
		HasWechatPublicKey:     strings.TrimSpace(item.Config.WechatPublicKeyEnc) != "",
		HasWechatPlatformCert:  strings.TrimSpace(item.Config.WechatPlatformCert) != "",
		HasWechatMPSecret:      strings.TrimSpace(item.Config.WechatMPSecretEnc) != "",
		HasWechatMiniAppSecret: strings.TrimSpace(item.Config.WechatMiniAppSecretEnc) != "",
		WechatAppIDs:           item.Config.WechatAppIDs,
		NotifyURLOverride:      item.Config.NotifyURLOverride,
		RenderedNotifyURL:      u.renderTemplate(tpl, map[string]string{"account_code": item.Code}),
		CreatedAt:              item.CreatedAt,
		UpdatedAt:              item.UpdatedAt,
	}
}

// buildProductChannelsView 组装产品支付渠道视图及渲染后的预览链接。
func (u *PaymentAccountUsecase) buildProductChannelsView(setting sharedmodel.PaymentChannelsSetting, productKey string) model.AdminProductPaymentChannelsView {
	aliCode := setting.Alipay.DefaultAccountCode
	if aliCode == "" {
		aliCode = "{account_code}"
	}
	wxCode := setting.Wechat.DefaultAccountCode
	if wxCode == "" {
		wxCode = "{account_code}"
	}
	return model.AdminProductPaymentChannelsView{
		Setting:              setting,
		RenderedCheckoutURL:  u.renderTemplate(setting.CheckoutURLTemplate, map[string]string{"product_key": productKey, "order_no": "{order_no}"}),
		RenderedAlipayNotify: u.renderTemplate(setting.Alipay.NotifyURLTemplate, map[string]string{"account_code": aliCode, "product_key": productKey}),
		RenderedWechatNotify: u.renderTemplate(setting.Wechat.NotifyURLTemplate, map[string]string{"account_code": wxCode, "product_key": productKey}),
	}
}

// renderTemplate 使用全局 url_vars 与运行时占位符渲染展示预览链接。
func (u *PaymentAccountUsecase) renderTemplate(tpl string, runtimeVars map[string]string) string {
	var urlVars map[string]string
	if u.config != nil {
		urlVars = u.config.URLVars
	}
	rendered, err := conf.ResolveURLTemplate(tpl, urlVars, runtimeVars)
	if err != nil {
		return tpl
	}
	return rendered
}

// evictAccountCache 在主库支付账号变更或删除后主动清除按 ID 与按 Code 缓存的 Redis 键。
func (u *PaymentAccountUsecase) evictAccountCache(ctx context.Context, id int, code string) {
	if u.cache == nil {
		return
	}
	_ = u.cache.Delete(ctx, rediskeys.PaymentAccountByID(id), rediskeys.PaymentAccountByCode(code))
}
