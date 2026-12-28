package commerce

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/pkg/paygateway"
	"project.com/pkg/paygateway/alipay"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/api/model"
)

// GetCheckoutSummary 返回公共收银台展示所需的脱敏订单摘要（支持登录态或免登录 payToken 鉴权）。
func (u *OrderUsecase) GetCheckoutSummary(ctx context.Context, target model.ProductTarget, userID int, orderNo, payToken string) (model.OrderCheckoutSummary, error) {
	orderNo = strings.TrimSpace(orderNo)
	if orderNo == "" {
		return model.OrderCheckoutSummary{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "订单号不能为空")
	}
	payCtx, err := u.orders.GetOrderPayContext(ctx, target.ID, orderNo)
	if err != nil {
		return model.OrderCheckoutSummary{}, err
	}
	if err = u.authorizeOrderAccess(target.ID, payCtx.UserID, userID, orderNo, payToken); err != nil {
		return model.OrderCheckoutSummary{}, err
	}
	channels := u.resolveAvailableChannels(ctx, target.ID, payCtx)
	returnURL := ""
	if payCtx.View.Params != nil {
		if raw, ok := payCtx.View.Params["returnUrl"].(string); ok {
			trimmed := strings.TrimSpace(raw)
			if parsed, parseErr := url.Parse(trimmed); parseErr == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" {
				returnURL = trimmed
			}
		}
	}
	return model.OrderCheckoutSummary{
		OrderNo:           payCtx.View.OrderNo,
		IsTemp:            payCtx.View.IsTemp,
		PlanName:          payCtx.View.PlanName,
		Currency:          payCtx.View.Currency,
		OrderAmountCents:  payCtx.View.OrderAmountCents,
		DiscountCents:     payCtx.View.DiscountCents,
		PayableCents:      payCtx.View.PayableCents,
		PaidCents:         payCtx.View.PaidCents,
		PayChannel:        payCtx.View.PayChannel,
		PayStatus:         payCtx.View.PayStatus,
		ChannelTradeNo:    payCtx.View.ChannelTradeNo,
		CanFreePay:        payCtx.View.IsTemp && payCtx.View.PayableCents == 0,
		AvailableChannels: channels,
		ReturnURL:         returnURL,
		ExpireAt:          payCtx.View.ExpireAt,
		PaidAt:            payCtx.View.PaidAt,
		CreatedAt:         payCtx.View.CreatedAt,
	}, nil
}

// InitiatePay 统一全渠道支付拉起入口（支持 0 元/券免付与支付宝 4 端形态，预留微信渠道与 oauthCode）。
func (u *OrderUsecase) InitiatePay(ctx context.Context, target model.ProductTarget, input model.OrderPayInitiateInput) (model.OrderPayInitiateResult, error) {
	orderNo := strings.TrimSpace(input.OrderNo)
	if orderNo == "" {
		return model.OrderPayInitiateResult{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "订单号不能为空")
	}
	payCtx, err := u.orders.GetOrderPayContext(ctx, target.ID, orderNo)
	if err != nil {
		return model.OrderPayInitiateResult{}, err
	}
	if err = u.authorizeOrderAccess(target.ID, payCtx.UserID, input.UserID, orderNo, input.PayToken); err != nil {
		return model.OrderPayInitiateResult{}, err
	}
	if !payCtx.View.IsTemp {
		view := payCtx.View
		return model.OrderPayInitiateResult{
			Paid:      true,
			Order:     &view,
			Channel:   view.PayChannel,
			TradeType: sharedmodel.PayTradeTypeFree,
		}, nil
	}
	if input.Channel == sharedmodel.PayChannelCoupon || payCtx.View.PayableCents == 0 {
		paid, payErr := u.PayByCouponOrFree(ctx, target, payCtx.UserID, orderNo, input.RequestID)
		if payErr != nil {
			return model.OrderPayInitiateResult{}, payErr
		}
		return model.OrderPayInitiateResult{
			Paid:      true,
			Order:     &paid,
			Channel:   sharedmodel.PayChannelCoupon,
			TradeType: sharedmodel.PayTradeTypeFree,
		}, nil
	}
	if input.Channel != sharedmodel.PayChannelAlipay {
		return model.OrderPayInitiateResult{}, model.NewError(model.ErrorInvalid, "PAYMENT_CHANNEL_NOT_SUPPORTED", "暂不支持该支付渠道")
	}
	tradeType := strings.ToLower(strings.TrimSpace(input.TradeType))
	if tradeType == "" {
		tradeType = sharedmodel.PayTradeTypePage
	}
	if !sharedmodel.IsValidAlipayTradeType(tradeType) {
		return model.OrderPayInitiateResult{}, model.NewError(model.ErrorInvalid, "INVALID_TRADE_TYPE", "支付宝仅支持 page / wap / app / qr 端形态")
	}

	var result model.OrderPayInitiateResult
	exec := func(runCtx context.Context) error {
		var runErr error
		result, runErr = u.initiateAlipayLocked(runCtx, target, payCtx, input, tradeType)
		return runErr
	}
	if u.locker != nil {
		lockKey := rediskeys.OrderPayLock(target.ID, orderNo)
		if err = u.locker.WithLock(ctx, lockKey, redisx.LockOptions{
			TTL:         orderPayLockTTL,
			WaitTimeout: 3 * time.Second,
		}, exec); err != nil {
			return model.OrderPayInitiateResult{}, err
		}
		return result, nil
	}
	if err = exec(ctx); err != nil {
		return model.OrderPayInitiateResult{}, err
	}
	return result, nil
}

// initiateAlipayLocked 在单笔订单分布式锁保护下解析三级收单账号、必要时关闭旧交易并拉起支付宝。
func (u *OrderUsecase) initiateAlipayLocked(
	ctx context.Context,
	target model.ProductTarget,
	payCtx model.OrderPayContext,
	input model.OrderPayInitiateInput,
	tradeType string,
) (model.OrderPayInitiateResult, error) {
	setting, err := u.orders.GetPaymentChannels(ctx, target.ID)
	if err != nil {
		return model.OrderPayInitiateResult{}, err
	}
	if !setting.Alipay.Enabled {
		return model.OrderPayInitiateResult{}, model.NewError(model.ErrorInvalid, "PAYMENT_CHANNEL_DISABLED", "当前产品未开启支付宝支付")
	}
	accountCode := strings.TrimSpace(payCtx.AlipayMchCode)
	if accountCode == "" {
		accountCode = strings.TrimSpace(setting.Alipay.DefaultAccountCode)
	}
	if accountCode == "" {
		return model.OrderPayInitiateResult{}, model.NewError(model.ErrorInvalid, "PAYMENT_CHANNEL_NOT_CONFIGURED", "当前产品与套餐均未配置支付宝收单账号")
	}
	creds, err := u.loadAccountCredentialsByCode(ctx, accountCode, sharedmodel.PayChannelAlipay)
	if err != nil {
		return model.OrderPayInitiateResult{}, err
	}
	gw, err := u.gateways.Get(sharedmodel.PayChannelAlipay)
	if err != nil {
		return model.OrderPayInitiateResult{}, model.NewError(model.ErrorUnavailable, "PAYMENT_CHANNEL_UNAVAILABLE", "支付宝网关未注册")
	}
	// 跨渠道、切账号或切换端形态重拉时，先尽力关闭上一渠道旧待付交易防冲突
	if payCtx.LastPayChannel > 0 && (payCtx.LastPayChannel != sharedmodel.PayChannelAlipay || payCtx.PayAccountID != creds.AccountID || (payCtx.LastTradeType != "" && payCtx.LastTradeType != tradeType)) {
		u.bestEffortClosePreviousPay(ctx, payCtx)
	}

	notifyURL := strings.TrimSpace(creds.NotifyURLOverride)
	if notifyURL == "" {
		notifyURL = u.renderURL(setting.Alipay.NotifyURLTemplate, map[string]string{
			"product_key":  target.Key,
			"account_code": creds.Code,
		})
	}
	returnURL := strings.TrimSpace(input.ReturnURL)
	if returnURL == "" {
		returnURL = u.buildReturnURL(setting, target, payCtx.View.OrderNo, payCtx.View.ExpireAt, input.PayToken)
	}
	var expireAt time.Time
	if payCtx.View.ExpireAt != nil {
		expireAt = *payCtx.View.ExpireAt
	}
	intent, err := gw.InitiatePay(ctx, paygateway.PayRequest{
		OrderNo:        payCtx.View.OrderNo,
		UserID:         payCtx.UserID,
		PlanName:       payCtx.View.PlanName,
		Currency:       payCtx.View.Currency,
		PayableCents:   payCtx.View.PayableCents,
		TradeType:      tradeType,
		NotifyURL:      notifyURL,
		ReturnURL:      returnURL,
		ExpireAt:       expireAt,
		PassbackParams: alipay.EncodePassback(target.ID, creds.AccountID),
		OAuthCode:      strings.TrimSpace(input.OAuthCode),
		ClientIP:       strings.TrimSpace(input.ClientIP),
		Credentials:    creds,
	})
	if err != nil {
		if errors.Is(err, paygateway.ErrPayWindowExpired) {
			return model.OrderPayInitiateResult{}, model.NewError(model.ErrorConflict, "ORDER_PAY_WINDOW_EXPIRED", "订单即将超时关闭，请重新下单")
		}
		return model.OrderPayInitiateResult{}, model.NewError(model.ErrorUnavailable, "ALIPAY_INITIATE_FAILED", "拉起支付宝支付失败，请稍后重试")
	}
	_ = u.orders.UpdateTempOrderPayAttempt(ctx, target.ID, payCtx.View.OrderNo, creds.AccountID, sharedmodel.PayChannelAlipay, tradeType)
	exp := intent.ExpireAt
	return model.OrderPayInitiateResult{
		Paid:        false,
		Channel:     sharedmodel.PayChannelAlipay,
		TradeType:   intent.TradeType,
		PayURL:      intent.PayURL,
		QRCode:      intent.QRCode,
		OrderStr:    intent.OrderStr,
		JSAPIParams: intent.JSAPIParams,
		ExpireAt:    &exp,
	}, nil
}

// SyncPay 主动向第三方网关查单并触发统一转正入账，消除同步回跳与扫码时的异步回调延迟。
func (u *OrderUsecase) SyncPay(ctx context.Context, target model.ProductTarget, input model.OrderPaySyncInput) (model.ClientOrderView, error) {
	orderNo := strings.TrimSpace(input.OrderNo)
	if orderNo == "" {
		return model.ClientOrderView{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "订单号不能为空")
	}
	payCtx, err := u.orders.GetOrderPayContext(ctx, target.ID, orderNo)
	if err != nil {
		return model.ClientOrderView{}, err
	}
	if err = u.authorizeOrderAccess(target.ID, payCtx.UserID, input.UserID, orderNo, input.PayToken); err != nil {
		return model.ClientOrderView{}, err
	}
	if !payCtx.View.IsTemp {
		return payCtx.View, nil
	}
	channel := payCtx.LastPayChannel
	if channel <= 0 {
		channel = sharedmodel.PayChannelAlipay
	}
	gw, err := u.gateways.Get(channel)
	if err != nil {
		return payCtx.View, nil
	}
	var creds *paygateway.AccountCredentials
	if payCtx.PayAccountID > 0 {
		creds, err = u.loadAccountCredentialsByID(ctx, payCtx.PayAccountID)
	} else {
		setting, setErr := u.orders.GetPaymentChannels(ctx, target.ID)
		if setErr == nil {
			code := strings.TrimSpace(payCtx.AlipayMchCode)
			if code == "" {
				code = strings.TrimSpace(setting.Alipay.DefaultAccountCode)
			}
			if code != "" {
				creds, err = u.loadAccountCredentialsByCode(ctx, code, channel)
			}
		}
	}
	if err != nil || creds == nil {
		return payCtx.View, nil
	}
	verified, err := gw.QueryPay(ctx, paygateway.QueryPayRequest{OrderNo: orderNo, Credentials: creds})
	if err != nil {
		if errors.Is(err, paygateway.ErrOrderNotPaid) {
			return payCtx.View, nil
		}
		return payCtx.View, nil
	}
	return u.settleAndPublishPaid(ctx, target, payCtx.UserID, verified, input.RequestID)
}

// settleAndPublishPaid 调用共享转正事务并在首次入账时投递 product.order.paid 异步队列事件。
func (u *OrderUsecase) settleAndPublishPaid(
	ctx context.Context,
	target model.ProductTarget,
	userID int,
	verified paygateway.VerifiedPayEvent,
	requestID string,
) (model.ClientOrderView, error) {
	settled, err := u.orders.SettleTempOrder(ctx, target.ID, toSettleInput(verified))
	if err != nil {
		return model.ClientOrderView{}, err
	}
	if settled.DuplicateCrossChannel && u.logger != nil {
		u.logger.Error("order.duplicate_payment_detected",
			"product_id", target.ID,
			"order_no", verified.OrderNo,
			"existing_channel", settled.ExistingPayChannel,
			"existing_trade_no", settled.ExistingTradeNo,
			"incoming_channel", verified.Channel,
			"incoming_trade_no", verified.ChannelTradeNo,
			"paid_cents", verified.PaidCents,
		)
		return settled.Order, nil
	}
	if !settled.AlreadyPaid && u.publisher != nil {
		evt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderPaid, target.ID, requestID, messaging.ProductOrderPaidPayload{
			OrderID:    settled.Order.ID,
			OrderNo:    settled.Order.OrderNo,
			UserID:     userID,
			PlanID:     settled.Order.PlanID,
			PlanType:   settled.Order.PlanType,
			SourceID:   settled.SourceID,
			PaidCents:  settled.Order.PaidCents,
			DeviceCode: settled.DeviceCode,
			DeviceOS:   settled.DeviceOS,
		})
		if evtErr == nil {
			pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			if pubErr := u.publisher.Publish(pubCtx, evt, target.QueueMode, target.Key); pubErr != nil && u.logger != nil {
				u.logger.Warn("publish product.order.paid after sync failed", "product_id", target.ID, "order_no", settled.Order.OrderNo, "error", pubErr)
			}
		}
	}
	return settled.Order, nil
}

// authorizeOrderAccess 校验调用方为订单归属登录用户或持有合法未过期免登录 payToken。
func (u *OrderUsecase) authorizeOrderAccess(productID, ownerUserID, callerUserID int, orderNo, payToken string) error {
	if callerUserID > 0 && callerUserID == ownerUserID {
		return nil
	}
	if u.tokens != nil && strings.TrimSpace(payToken) != "" {
		if err := u.tokens.Verify(payToken, productID, orderNo, time.Now().UTC()); err == nil {
			return nil
		}
	}
	return model.NewError(model.ErrorForbidden, "ORDER_ACCESS_DENIED", "无权访问或支付该笔订单")
}

// attachCheckoutLink 为新建未支付临时订单签发免登 payToken 并拼装公共收银台 URL。
func (u *OrderUsecase) attachCheckoutLink(ctx context.Context, target model.ProductTarget, view *model.ClientOrderView) {
	if view == nil || !view.IsTemp || u.tokens == nil {
		return
	}
	exp := time.Now().UTC().Add(sharedmodel.TempOrderDefaultTTL)
	if view.ExpireAt != nil && !view.ExpireAt.IsZero() {
		exp = *view.ExpireAt
	}
	token := u.tokens.Sign(target.ID, view.OrderNo, exp)
	view.PayToken = token
	setting, err := u.orders.GetPaymentChannels(ctx, target.ID)
	if err != nil {
		setting = sharedmodel.DefaultPaymentChannelsSetting()
	}
	base := u.renderURL(setting.CheckoutURLTemplate, map[string]string{
		"product_key": target.Key,
		"order_no":    view.OrderNo,
	})
	view.CheckoutURL = appendQueryParams(base, map[string]string{"token": token})
}

// buildReturnURL 构造支付宝同步回跳地址（即该笔订单的公共收银台 URL 并附带 returning=1）。
func (u *OrderUsecase) buildReturnURL(setting sharedmodel.PaymentChannelsSetting, target model.ProductTarget, orderNo string, expireAt *time.Time, payToken string) string {
	token := strings.TrimSpace(payToken)
	if token == "" && u.tokens != nil {
		exp := time.Now().UTC().Add(sharedmodel.TempOrderDefaultTTL)
		if expireAt != nil && !expireAt.IsZero() {
			exp = *expireAt
		}
		token = u.tokens.Sign(target.ID, orderNo, exp)
	}
	base := u.renderURL(setting.CheckoutURLTemplate, map[string]string{
		"product_key": target.Key,
		"order_no":    orderNo,
	})
	return appendQueryParams(base, map[string]string{"token": token, "returning": "1"})
}

// resolveAvailableChannels 根据应付金额与产品渠道设置返回收银台可用支付方式列表。
func (u *OrderUsecase) resolveAvailableChannels(ctx context.Context, productID int, payCtx model.OrderPayContext) []string {
	if !payCtx.View.IsTemp {
		return []string{}
	}
	if payCtx.View.PayableCents == 0 {
		return []string{"coupon"}
	}
	setting, err := u.orders.GetPaymentChannels(ctx, productID)
	if err != nil {
		return []string{}
	}
	channels := make([]string, 0, 2)
	if setting.Alipay.Enabled && (strings.TrimSpace(payCtx.AlipayMchCode) != "" || strings.TrimSpace(setting.Alipay.DefaultAccountCode) != "") {
		channels = append(channels, "alipay")
	}
	if setting.Wechat.Enabled && (strings.TrimSpace(payCtx.WechatMchCode) != "" || strings.TrimSpace(setting.Wechat.DefaultAccountCode) != "") {
		channels = append(channels, "wechat")
	}
	return channels
}

// loadAccountCredentialsByCode 按唯一编码加载并解密主库启用中的支付账号凭证。
func (u *OrderUsecase) loadAccountCredentialsByCode(ctx context.Context, code string, expectProvider int) (*paygateway.AccountCredentials, error) {
	acc, err := u.orders.GetPaymentAccountByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if acc.Status != sharedmodel.PaymentAccountStatusEnabled || acc.Provider != expectProvider {
		return nil, model.NewError(model.ErrorInvalid, "PAYMENT_ACCOUNT_DISABLED", "目标收单支付账号已停用或渠道不匹配")
	}
	creds, err := u.cipher.DecryptAccountCredentials(paygateway.DecryptAccountInput{
		AccountID: acc.ID,
		Code:      acc.Code,
		Provider:  acc.Provider,
		MchID:     acc.MchID,
		AppID:     acc.AppID,
		SignMode:  acc.SignMode,
		IsSandbox: acc.IsSandbox,
		Config:    acc.Config,
		UpdatedAt: acc.UpdatedAt,
	})
	if err != nil {
		return nil, model.NewError(model.ErrorInternal, "PAYMENT_CREDENTIAL_ERROR", "解密收单账号凭证失败")
	}
	return creds, nil
}

// loadAccountCredentialsByID 按主键 ID 加载并解密主库支付账号凭证（用于历史单查单与关单）。
func (u *OrderUsecase) loadAccountCredentialsByID(ctx context.Context, id int) (*paygateway.AccountCredentials, error) {
	acc, err := u.orders.GetPaymentAccountByID(ctx, id)
	if err != nil {
		return nil, err
	}
	creds, err := u.cipher.DecryptAccountCredentials(paygateway.DecryptAccountInput{
		AccountID: acc.ID,
		Code:      acc.Code,
		Provider:  acc.Provider,
		MchID:     acc.MchID,
		AppID:     acc.AppID,
		SignMode:  acc.SignMode,
		IsSandbox: acc.IsSandbox,
		Config:    acc.Config,
		UpdatedAt: acc.UpdatedAt,
	})
	if err != nil {
		return nil, model.NewError(model.ErrorInternal, "PAYMENT_CREDENTIAL_ERROR", "解密收单账号凭证失败")
	}
	return creds, nil
}

// bestEffortClosePreviousPay 在切换渠道/账号/端形态重拉时尽力关闭上一笔渠道待付交易。
func (u *OrderUsecase) bestEffortClosePreviousPay(ctx context.Context, payCtx model.OrderPayContext) {
	if payCtx.LastPayChannel <= 0 || payCtx.PayAccountID <= 0 {
		return
	}
	gw, err := u.gateways.Get(payCtx.LastPayChannel)
	if err != nil {
		return
	}
	creds, err := u.loadAccountCredentialsByID(ctx, payCtx.PayAccountID)
	if err != nil {
		return
	}
	closeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_ = gw.ClosePay(closeCtx, paygateway.ClosePayRequest{OrderNo: payCtx.View.OrderNo, Credentials: creds})
}

// renderURL 替换模板中的全局 url_vars（含默认本地 common_url 回退）与运行时占位符。
func (u *OrderUsecase) renderURL(tpl string, runtimeVars map[string]string) string {
	vars := map[string]string{
		"api_url":    "http://127.0.0.1:8000",
		"common_url": "http://127.0.0.1:8002",
	}
	if u.config != nil {
		for k, v := range u.config.URLVars {
			if strings.TrimSpace(v) != "" {
				vars[k] = strings.TrimSpace(v)
			}
		}
	}
	rendered, err := conf.ResolveURLTemplate(tpl, vars, runtimeVars)
	if err != nil {
		return tpl
	}
	return rendered
}

// toSettleInput 将网关验证通过的标准支付事件转换为仓储层转正入账参数。
func toSettleInput(ev paygateway.VerifiedPayEvent) model.SettleOrderInput {
	return model.SettleOrderInput{
		OrderNo:        ev.OrderNo,
		PayChannel:     ev.Channel,
		PayAccountID:   ev.AccountID,
		ChannelTradeNo: ev.ChannelTradeNo,
		PaidCents:      ev.PaidCents,
		PaidAt:         ev.PaidAt,
		PayNotifyRaw:   ev.RawPayload,
	}
}

// appendQueryParams 向 URL 安全追加查询参数。
func appendQueryParams(rawURL string, extra map[string]string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := parsed.Query()
	for k, v := range extra {
		if strings.TrimSpace(v) != "" {
			q.Set(k, v)
		}
	}
	parsed.RawQuery = q.Encode()
	return parsed.String()
}
