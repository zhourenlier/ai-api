package commerce

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/pkg/paygateway"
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
	wechatMpAppID, wechatOAuthURL := u.buildWechatCheckoutOAuth(ctx, target, payCtx, payToken, channels)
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
		WechatMpAppID:     wechatMpAppID,
		WechatOAuthURL:    wechatOAuthURL,
		ReturnURL:         returnURL,
		ExpireAt:          payCtx.View.ExpireAt,
		PaidAt:            payCtx.View.PaidAt,
		CreatedAt:         payCtx.View.CreatedAt,
	}, nil
}

// InitiatePay 统一全渠道支付拉起入口（支持 0 元/券免付、支付宝 4 端与微信 5 端形态，使用数据库持久化 pay_seq 防重拉冲突）。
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
	tradeType, err := normalizeAndValidateTradeType(input.Channel, input.TradeType)
	if err != nil {
		return model.OrderPayInitiateResult{}, err
	}

	var result model.OrderPayInitiateResult
	exec := func(runCtx context.Context) error {
		latestCtx, loadErr := u.orders.GetOrderPayContext(runCtx, target.ID, orderNo)
		if loadErr != nil {
			return loadErr
		}
		if !latestCtx.View.IsTemp {
			view := latestCtx.View
			result = model.OrderPayInitiateResult{Paid: true, Order: &view, Channel: view.PayChannel, TradeType: sharedmodel.PayTradeTypeFree}
			return nil
		}
		var runErr error
		result, runErr = u.initiateChannelLocked(runCtx, target, latestCtx, input, tradeType)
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

// initiateChannelLocked 在订单分布式锁保护下统一完成三级账号解析、切端关旧单并递增持久化 pay_seq 及网关统一下单。
func (u *OrderUsecase) initiateChannelLocked(
	ctx context.Context,
	target model.ProductTarget,
	payCtx model.OrderPayContext,
	input model.OrderPayInitiateInput,
	tradeType string,
) (model.OrderPayInitiateResult, error) {
	setting, notifyTpl, creds, err := u.resolveChannelAccount(ctx, target.ID, payCtx, input.Channel)
	if err != nil {
		return model.OrderPayInitiateResult{}, err
	}
	gw, err := u.gateways.Get(input.Channel)
	if err != nil {
		return model.OrderPayInitiateResult{}, model.NewError(model.ErrorUnavailable, "PAYMENT_CHANNEL_UNAVAILABLE", "目标支付网关未注册")
	}

	openID := ""
	if input.Channel == sharedmodel.PayChannelWechat {
		openID, err = u.resolveWechatPayerOpenID(ctx, target.ID, payCtx.UserID, creds, tradeType, input.OAuthCode)
		if err != nil {
			return model.OrderPayInitiateResult{}, err
		}
	}

	nextSeq := payCtx.PaySeq
	needRotate := payCtx.LastPayChannel > 0 &&
		(payCtx.LastPayChannel != input.Channel || payCtx.PayAccountID != creds.AccountID || (payCtx.LastTradeType != "" && payCtx.LastTradeType != tradeType))
	if needRotate {
		u.bestEffortClosePreviousPay(ctx, payCtx)
		nextSeq++
	}
	outTradeNo := gw.ExternalOrderNo(payCtx.View.OrderNo, nextSeq)

	notifyURL := strings.TrimSpace(creds.NotifyURLOverride)
	if notifyURL == "" {
		notifyURL = u.renderURL(notifyTpl, map[string]string{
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
		PassbackParams: gw.EncodeCallbackContext(target.ID, creds.AccountID),
		OAuthCode:      strings.TrimSpace(input.OAuthCode),
		OpenID:         openID,
		ClientIP:       strings.TrimSpace(input.ClientIP),
		Credentials:    creds,
		Extra:          map[string]any{"outTradeNo": outTradeNo},
	})
	if err != nil {
		if errors.Is(err, paygateway.ErrPayWindowExpired) {
			return model.OrderPayInitiateResult{}, model.NewError(model.ErrorConflict, "ORDER_PAY_WINDOW_EXPIRED", "订单即将超时关闭，请重新下单")
		}
		return model.OrderPayInitiateResult{}, model.NewError(model.ErrorUnavailable, "PAYMENT_INITIATE_FAILED", "拉起支付失败，请稍后重试")
	}
	_ = u.orders.UpdateTempOrderPayAttempt(ctx, model.UpdatePayAttemptInput{
		ProductID:    target.ID,
		OrderNo:      payCtx.View.OrderNo,
		PayAccountID: creds.AccountID,
		PayChannel:   input.Channel,
		TradeType:    tradeType,
		PaySeq:       nextSeq,
	})
	exp := intent.ExpireAt
	return model.OrderPayInitiateResult{
		Paid:         false,
		Channel:      input.Channel,
		TradeType:    intent.TradeType,
		PayURL:       intent.PayURL,
		QRCode:       intent.QRCode,
		OrderStr:     intent.OrderStr,
		JSAPIParams:  intent.JSAPIParams,
		ClientParams: intent.ClientParams,
		ExpireAt:     &exp,
	}, nil
}

// SyncPay 主动向第三方网关查单并触发统一转正入账（使用数据库持久化 pay_seq 还原最新外部商户订单号）。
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
		_, _, creds, err = u.resolveChannelAccount(ctx, target.ID, payCtx, channel)
	}
	if err != nil || creds == nil {
		return payCtx.View, nil
	}
	queryOrderNo := gw.ExternalOrderNo(orderNo, payCtx.PaySeq)
	verified, err := gw.QueryPay(ctx, paygateway.QueryPayRequest{OrderNo: queryOrderNo, Credentials: creds})
	if err != nil {
		return payCtx.View, nil
	}
	return u.settleAndPublishPaid(ctx, target, payCtx.UserID, creds, verified, input.RequestID)
}

// settleAndPublishPaid 调用共享转正事务（含重复付款复制建单）并在首次入账时投递 product.order.paid 异步队列事件。
func (u *OrderUsecase) settleAndPublishPaid(
	ctx context.Context,
	target model.ProductTarget,
	userID int,
	creds *paygateway.AccountCredentials,
	verified paygateway.VerifiedPayEvent,
	requestID string,
) (model.ClientOrderView, error) {
	settled, err := u.orders.SettleTempOrder(ctx, target.ID, toSettleInput(creds, verified))
	if err != nil {
		return model.ClientOrderView{}, err
	}
	if settled.DuplicateOrderCreated && u.logger != nil {
		u.logger.Warn("order.duplicate_payment_order_created",
			"product_id", target.ID,
			"source_order_no", settled.SourceOrderNo,
			"new_order_no", settled.Order.OrderNo,
			"pay_channel", verified.Channel,
			"channel_trade_no", verified.ChannelTradeNo,
			"paid_cents", verified.PaidCents,
		)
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

// resolveChannelAccount 按三级优先级（套餐覆盖 → 产品默认）解析指定支付渠道的启用开关、回调模板与解密凭证。
func (u *OrderUsecase) resolveChannelAccount(
	ctx context.Context,
	productID int,
	payCtx model.OrderPayContext,
	channel int,
) (sharedmodel.PaymentChannelsSetting, string, *paygateway.AccountCredentials, error) {
	setting, err := u.orders.GetPaymentChannels(ctx, productID)
	if err != nil {
		return sharedmodel.PaymentChannelsSetting{}, "", nil, err
	}
	var (
		enabled     bool
		accountCode string
		notifyTpl   string
	)
	switch channel {
	case sharedmodel.PayChannelAlipay:
		enabled = setting.Alipay.Enabled
		accountCode = strings.TrimSpace(payCtx.AlipayMchCode)
		if accountCode == "" {
			accountCode = strings.TrimSpace(setting.Alipay.DefaultAccountCode)
		}
		notifyTpl = setting.Alipay.NotifyURLTemplate
	case sharedmodel.PayChannelWechat:
		enabled = setting.Wechat.Enabled
		accountCode = strings.TrimSpace(payCtx.WechatMchCode)
		if accountCode == "" {
			accountCode = strings.TrimSpace(setting.Wechat.DefaultAccountCode)
		}
		notifyTpl = setting.Wechat.NotifyURLTemplate
	default:
		return setting, "", nil, model.NewError(model.ErrorInvalid, "PAYMENT_CHANNEL_NOT_SUPPORTED", "暂不支持该支付渠道")
	}
	if !enabled {
		return setting, "", nil, model.NewError(model.ErrorInvalid, "PAYMENT_CHANNEL_DISABLED", "当前产品未开启该支付渠道")
	}
	if accountCode == "" {
		return setting, "", nil, model.NewError(model.ErrorInvalid, "PAYMENT_CHANNEL_NOT_CONFIGURED", "当前产品与套餐均未配置该渠道收单账号")
	}
	creds, err := u.loadAccountCredentialsByCode(ctx, accountCode, channel)
	if err != nil {
		return setting, "", nil, err
	}
	return setting, notifyTpl, creds, nil
}

// normalizeAndValidateTradeType 规范化并校验不同渠道支持的终端支付形态。
func normalizeAndValidateTradeType(channel int, raw string) (string, error) {
	tradeType := strings.ToLower(strings.TrimSpace(raw))
	switch channel {
	case sharedmodel.PayChannelAlipay:
		if tradeType == "" {
			tradeType = sharedmodel.PayTradeTypePage
		}
		if !sharedmodel.IsValidAlipayTradeType(tradeType) {
			return "", model.NewError(model.ErrorInvalid, "INVALID_TRADE_TYPE", "支付宝仅支持 page / wap / app / qr 端形态")
		}
		return tradeType, nil
	case sharedmodel.PayChannelWechat:
		if tradeType == "" {
			tradeType = sharedmodel.PayTradeTypeH5
		}
		if !sharedmodel.IsValidWechatTradeType(tradeType) {
			return "", model.NewError(model.ErrorInvalid, "INVALID_TRADE_TYPE", "微信支付仅支持 jsapi / h5 / miniapp / app / qr 端形态")
		}
		return tradeType, nil
	default:
		return "", model.NewError(model.ErrorInvalid, "PAYMENT_CHANNEL_NOT_SUPPORTED", "暂不支持该支付渠道")
	}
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

// buildReturnURL 构造同步回跳地址（即该笔订单的公共收银台 URL 并附带 returning=1）。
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

// bestEffortClosePreviousPay 在切换渠道/账号/端形态重拉时使用上次持久化 pay_seq 尽力关闭旧渠道待付交易。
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
	closeOrderNo := gw.ExternalOrderNo(payCtx.View.OrderNo, payCtx.PaySeq)
	closeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_ = gw.ClosePay(closeCtx, paygateway.ClosePayRequest{OrderNo: closeOrderNo, Credentials: creds})
}

// renderURL 通过统一 paygateway.RenderNotifyURL 替换全局 url_vars 与运行时占位符。
func (u *OrderUsecase) renderURL(tpl string, runtimeVars map[string]string) string {
	var urlVars map[string]string
	if u.config != nil {
		urlVars = u.config.URLVars
	}
	return paygateway.RenderNotifyURL(urlVars, tpl, runtimeVars)
}

// toSettleInput 将网关验证通过的标准支付事件转换为仓储层转正入账参数（含商户号与渠道实付单号快照）。
func toSettleInput(creds *paygateway.AccountCredentials, ev paygateway.VerifiedPayEvent) model.SettleOrderInput {
	mchID := strings.TrimSpace(ev.MchID)
	if mchID == "" && creds != nil {
		mchID = strings.TrimSpace(creds.MchID)
	}
	return model.SettleOrderInput{
		OrderNo:           ev.OrderNo,
		PayChannel:        ev.Channel,
		PayAccountID:      ev.AccountID,
		PayMchID:          mchID,
		ChannelTradeNo:    ev.ChannelTradeNo,
		ChannelOutTradeNo: ev.OutTradeNo,
		PaidCents:         ev.PaidCents,
		PaidAt:            ev.PaidAt,
		PayNotifyRaw:      ev.RawPayload,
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
