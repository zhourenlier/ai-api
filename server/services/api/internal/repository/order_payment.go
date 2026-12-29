package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	defaultent "project.com/data/default/ent"
	productent "project.com/data/product/ent"
	orderdata "project.com/data/product/order"
	sharedmodel "project.com/model"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/api/model"
)

const paymentConfigCacheTTL = 5 * time.Minute

// GetPaymentChannels 读取当前产品子库的支付渠道默认账号与收银台 URL 模板设置（优先走 5 分钟 Redis 共享缓存，异常自动降级回源 DB）。
func (r *orderRepository) GetPaymentChannels(ctx context.Context, productID int) (sharedmodel.PaymentChannelsSetting, error) {
	cacheKey := rediskeys.PaymentChannelsSetting(productID)
	if r.cache != nil {
		if raw, err := r.cache.GetBytes(ctx, cacheKey); err == nil {
			var cached sharedmodel.PaymentChannelsSetting
			if json.Unmarshal(raw, &cached) == nil {
				return cached, nil
			}
		}
	}
	db, err := openClientProductDB(ctx, r.manager, productID)
	if err != nil {
		return sharedmodel.PaymentChannelsSetting{}, err
	}
	setting, err := db.Settings().GetPaymentChannels(ctx)
	if err != nil {
		return sharedmodel.PaymentChannelsSetting{}, mapClientOrderError(err)
	}
	if r.cache != nil {
		_ = r.cache.SetJSON(ctx, cacheKey, setting, paymentConfigCacheTTL)
	}
	return setting, nil
}

// GetPaymentAccountByCode 按账号唯一编码查询全局支付账号快照（优先走 5 分钟 Redis 缓存，后台变更时级联失效）。
func (r *orderRepository) GetPaymentAccountByCode(ctx context.Context, code string) (*model.PaymentAccountRecord, error) {
	cacheKey := rediskeys.PaymentAccountByCode(code)
	if r.cache != nil {
		if raw, err := r.cache.GetBytes(ctx, cacheKey); err == nil {
			var cached model.PaymentAccountRecord
			if json.Unmarshal(raw, &cached) == nil && cached.ID > 0 {
				return &cached, nil
			}
		}
	}
	if r.accounts == nil {
		return nil, model.NewError(model.ErrorUnavailable, "PAYMENT_CHANNEL_NOT_CONFIGURED", "支付账号池尚未初始化")
	}
	row, err := r.accounts.GetByCode(ctx, code)
	if err != nil {
		if defaultent.IsNotFound(err) {
			return nil, model.NewError(model.ErrorInvalid, "PAYMENT_ACCOUNT_NOT_FOUND", "收单支付账号不存在")
		}
		return nil, model.NewError(model.ErrorInternal, "INTERNAL_ERROR", "查询支付账号失败")
	}
	rec := toPaymentAccountRecord(row)
	if r.cache != nil && rec != nil {
		_ = r.cache.SetJSON(ctx, cacheKey, rec, paymentConfigCacheTTL)
	}
	return rec, nil
}

// GetPaymentAccountByID 按整数主键 ID 查询全局支付账号快照（优先走 5 分钟 Redis 缓存，后台变更时级联失效）。
func (r *orderRepository) GetPaymentAccountByID(ctx context.Context, id int) (*model.PaymentAccountRecord, error) {
	cacheKey := rediskeys.PaymentAccountByID(id)
	if r.cache != nil {
		if raw, err := r.cache.GetBytes(ctx, cacheKey); err == nil {
			var cached model.PaymentAccountRecord
			if json.Unmarshal(raw, &cached) == nil && cached.ID > 0 {
				return &cached, nil
			}
		}
	}
	if r.accounts == nil {
		return nil, model.NewError(model.ErrorUnavailable, "PAYMENT_CHANNEL_NOT_CONFIGURED", "支付账号池尚未初始化")
	}
	row, err := r.accounts.GetByID(ctx, id)
	if err != nil {
		if defaultent.IsNotFound(err) {
			return nil, model.NewError(model.ErrorInvalid, "PAYMENT_ACCOUNT_NOT_FOUND", "收单支付账号不存在")
		}
		return nil, model.NewError(model.ErrorInternal, "INTERNAL_ERROR", "查询支付账号失败")
	}
	rec := toPaymentAccountRecord(row)
	if r.cache != nil && rec != nil {
		_ = r.cache.SetJSON(ctx, cacheKey, rec, paymentConfigCacheTTL)
	}
	return rec, nil
}

// GetOrderPayContext 按订单号加载临时单或正式单的完整支付上下文（供公共收银台摘要、拉起支付与主动查单使用）。
func (r *orderRepository) GetOrderPayContext(ctx context.Context, productID int, orderNo string) (model.OrderPayContext, error) {
	db, err := openClientProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.OrderPayContext{}, err
	}
	if formal, findErr := db.Orders().GetByOrderNo(ctx, orderNo); findErr == nil {
		view := toClientOrderViewFromFormal(formal)
		view.ChannelTradeNo = formal.ChannelTradeNo
		return model.OrderPayContext{
			View:          view,
			UserID:        formal.UserID,
			PayAccountID:  formal.PayAccountID,
			AlipayMchCode: formal.PlanSnapshot.PaymentConfig.AlipayMchID,
			WechatMchCode: formal.PlanSnapshot.PaymentConfig.WechatMchID,
		}, nil
	} else if !productent.IsNotFound(findErr) {
		return model.OrderPayContext{}, mapClientOrderError(findErr)
	}
	temp, tempErr := db.TempOrders().GetByOrderNo(ctx, orderNo)
	if tempErr != nil {
		return model.OrderPayContext{}, mapClientOrderError(tempErr)
	}
	return model.OrderPayContext{
		View:           toClientOrderViewFromTemp(temp),
		UserID:         temp.UserID,
		PayAccountID:   temp.PayAccountID,
		LastPayChannel: temp.LastPayChannel,
		LastTradeType:  temp.LastTradeType,
		PaySeq:         temp.PaySeq,
		AlipayMchCode:  temp.PlanSnapshot.PaymentConfig.AlipayMchID,
		WechatMchCode:  temp.PlanSnapshot.PaymentConfig.WechatMchID,
		SourceID:       temp.SourceID,
		DeviceCode:     temp.DeviceCode,
		DeviceOS:       temp.DeviceOs,
	}, nil
}

// UpdateTempOrderPayAttempt 持久化更新临时订单最近一次拉起支付所绑定的收单账号、渠道、端形态与重拉序号。
func (r *orderRepository) UpdateTempOrderPayAttempt(ctx context.Context, input model.UpdatePayAttemptInput) error {
	db, err := openClientProductDB(ctx, r.manager, input.ProductID)
	if err != nil {
		return err
	}
	if err = db.TempOrders().UpdatePayAttempt(ctx, input.OrderNo, input.PayAccountID, input.PayChannel, input.TradeType, input.PaySeq); err != nil {
		return mapClientOrderError(err)
	}
	return nil
}

// SettleTempOrder 调用产品子库共享原子转正事务完成临时单入账，并回传是否命中同流水幂等或重复付款复制建单。
func (r *orderRepository) SettleTempOrder(ctx context.Context, productID int, input model.SettleOrderInput) (model.OrderPaidConfirmResult, error) {
	db, err := openClientProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.OrderPaidConfirmResult{}, err
	}
	res, err := db.SettleTempOrder(ctx, orderdata.SettleTempOrderInput{
		OrderNo:           input.OrderNo,
		PayChannel:        input.PayChannel,
		PayAccountID:      input.PayAccountID,
		PayMchID:          input.PayMchID,
		ChannelTradeNo:    input.ChannelTradeNo,
		ChannelOutTradeNo: input.ChannelOutTradeNo,
		PaidCents:         input.PaidCents,
		PaidAt:            input.PaidAt,
		PayNotifyRaw:      input.PayNotifyRaw,
	})
	if err != nil {
		if errors.Is(err, orderdata.ErrTempOrderNotFound) {
			return model.OrderPaidConfirmResult{}, model.NewError(model.ErrorNotFound, "ORDER_NOT_FOUND", "订单不存在或已过期清理")
		}
		if errors.Is(err, orderdata.ErrPayAmountMismatch) {
			return model.OrderPaidConfirmResult{}, model.NewError(model.ErrorConflict, "ORDER_AMOUNT_MISMATCH", "实付金额与订单应付金额不一致")
		}
		return model.OrderPaidConfirmResult{}, mapClientOrderError(err)
	}
	view := toClientOrderViewFromFormal(res.Order)
	view.ChannelTradeNo = res.Order.ChannelTradeNo
	out := model.OrderPaidConfirmResult{
		Order:                 view,
		AlreadyPaid:           res.AlreadyPaid,
		DuplicateOrderCreated: res.DuplicateOrderCreated,
		SourceOrderNo:         res.SourceOrderNo,
	}
	if extra, extraErr := db.OrderExtras().GetByOrderID(ctx, res.Order.ID); extraErr == nil && extra != nil {
		out.SourceID = extra.SourceID
		out.DeviceCode = extra.DeviceCode
		out.DeviceOS = extra.DeviceOs
	}
	return out, nil
}

// GetWechatOAuthSecretCipherByAppID 按平台与 AppID 定向查询主库 oauth_apps 密钥密文（带 5 分钟 Redis 读缓存，避免全表扫描）。
func (r *orderRepository) GetWechatOAuthSecretCipherByAppID(ctx context.Context, appID string) (string, error) {
	target := strings.TrimSpace(appID)
	if r.oauthApps == nil || target == "" {
		return "", nil
	}
	cacheKey := rediskeys.OAuthAppSecretByAppID(sharedmodel.OAuthProviderWeChat, target)
	if r.cache != nil {
		if raw, err := r.cache.GetBytes(ctx, cacheKey); err == nil {
			var cached string
			if json.Unmarshal(raw, &cached) == nil {
				return cached, nil
			}
		}
	}
	app, err := r.oauthApps.FindEnabledByProviderAndAppID(ctx, sharedmodel.OAuthProviderWeChat, target)
	if err != nil {
		if defaultent.IsNotFound(err) {
			return "", nil
		}
		return "", err
	}
	secret := strings.TrimSpace(app.Config.SecretCipher)
	if r.cache != nil && secret != "" {
		_ = r.cache.SetJSON(ctx, cacheKey, secret, paymentConfigCacheTTL)
	}
	return secret, nil
}

// FindUserWechatOpenID 从产品子库 user_oauth_bindings 查询该用户已绑定同 AppID 的微信 OpenID。
func (r *orderRepository) FindUserWechatOpenID(ctx context.Context, productID, userID int, appID string) (string, error) {
	target := strings.TrimSpace(appID)
	if userID <= 0 || target == "" {
		return "", nil
	}
	db, err := openClientProductDB(ctx, r.manager, productID)
	if err != nil {
		return "", err
	}
	bindings, err := db.UserOAuthBindings().ListByUserAndProvider(ctx, userID, sharedmodel.OAuthProviderWeChat)
	if err != nil {
		return "", err
	}
	for _, b := range bindings {
		if strings.TrimSpace(b.AppID) == target && strings.TrimSpace(b.OpenID) != "" {
			return strings.TrimSpace(b.OpenID), nil
		}
	}
	return "", nil
}

// toPaymentAccountRecord 将主库 Ent 支付账号实体映射为服务层领域记录。
func toPaymentAccountRecord(row *defaultent.PaymentAccount) *model.PaymentAccountRecord {
	if row == nil {
		return nil
	}
	return &model.PaymentAccountRecord{
		ID:        row.ID,
		Provider:  row.Provider,
		Code:      row.Code,
		Name:      row.Name,
		MchID:     row.MchID,
		AppID:     row.AppID,
		SignMode:  row.SignMode,
		IsSandbox: row.IsSandbox,
		Status:    row.Status,
		Config:    row.Config,
		UpdatedAt: row.UpdatedAt,
	}
}
