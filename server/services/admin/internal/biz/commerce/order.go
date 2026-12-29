package commerce

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/pkg/paygateway"
	commercerepo "project.com/services/admin/internal/repository/commerce"
	"project.com/services/admin/model"
)

// OrderUsecase 承载管理端订单查询、统一退款确认（含支付宝/微信原路退款与异步队列）、全局回调设置与回调重推业务逻辑。
type OrderUsecase struct {
	config    *conf.Configs
	orders    commercerepo.OrderRepository
	accounts  commercerepo.PaymentAccountRepository
	cipher    *paygateway.SecretCipher
	gateways  *paygateway.Registry
	publisher EventPublisher
	logger    *slog.Logger
}

// NewOrderUsecase 创建管理端订单与退款回调业务用例。
func NewOrderUsecase(
	config *conf.Configs,
	orders commercerepo.OrderRepository,
	accounts commercerepo.PaymentAccountRepository,
	cipher *paygateway.SecretCipher,
	gateways *paygateway.Registry,
	publisher EventPublisher,
	logger *slog.Logger,
) *OrderUsecase {
	return &OrderUsecase{
		config:    config,
		orders:    orders,
		accounts:  accounts,
		cipher:    cipher,
		gateways:  gateways,
		publisher: publisher,
		logger:    logger,
	}
}

// ListOrders 分页查询指定产品下的正式订单列表。
func (u *OrderUsecase) ListOrders(ctx context.Context, productID int, filter model.AdminOrderListFilter, page model.Page) ([]model.AdminOrder, int, error) {
	return u.orders.ListOrders(ctx, productID, filter, page.Normalize())
}

// GetOrderDetail 查询单笔正式订单完整详情（含 1:1 归因冷数据与支付原始报文）。
func (u *OrderUsecase) GetOrderDetail(ctx context.Context, productID, orderID int) (model.AdminOrder, error) {
	if orderID <= 0 {
		return model.AdminOrder{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "订单 ID 必须为正整数")
	}
	return u.orders.GetOrderDetail(ctx, productID, orderID)
}

// ListTempOrders 分页查询指定产品下的未支付临时订单列表。
func (u *OrderUsecase) ListTempOrders(ctx context.Context, productID int, filter model.AdminTempOrderListFilter, page model.Page) ([]model.AdminTempOrder, int, error) {
	return u.orders.ListTempOrders(ctx, productID, filter, page.Normalize())
}

// RefundOrder 通过统一退款入口完成退款落单并立即投递 product.order.refunded 异步事件（由队列回收会员权益、原路退回优惠券与推送退款回调）。
func (u *OrderUsecase) RefundOrder(ctx context.Context, input model.AdminOrderRefundInput) (model.AdminOrderRefund, error) {
	if input.OrderID <= 0 {
		return model.AdminOrderRefund{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "订单 ID 必须为正整数")
	}
	reason := strings.TrimSpace(input.Reason)
	if len([]rune(reason)) > 255 {
		return model.AdminOrderRefund{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "退款原因不能超过 255 个字符")
	}
	now := time.Now().UTC()
	refundNo := sharedmodel.GenerateRefundNo(now)
	refund, err := u.orders.ConfirmOrderRefund(ctx, commercerepo.ConfirmOrderRefundInput{
		ProductID:       input.ProductID,
		OrderID:         input.OrderID,
		OperatorAdminID: input.OperatorAdminID,
		RefundNo:        refundNo,
		Reason:          reason,
		Now:             now,
	})
	if err != nil {
		return model.AdminOrderRefund{}, err
	}
	res, gwErr := u.dispatchGatewayRefund(ctx, input.ProductID, input.OrderID, refund, reason)
	if gwErr != nil {
		_ = u.orders.AbortOrderRefund(context.WithoutCancel(ctx), commercerepo.AbortOrderRefundInput{
			ProductID:  input.ProductID,
			OrderID:    input.OrderID,
			RefundNo:   refund.RefundNo,
			FailReason: gwErr.Error(),
			Now:        time.Now().UTC(),
		})
		return model.AdminOrderRefund{}, model.NewError(model.ErrorUnavailable, "REFUND_GATEWAY_FAILED", "三方支付渠道退款失败，已回滚订单状态，请稍后重试")
	}
	if res.Succeeded {
		_ = u.orders.FinalizeOrderRefund(ctx, commercerepo.FinalizeOrderRefundInput{
			ProductID:       input.ProductID,
			OrderID:         input.OrderID,
			RefundNo:        refund.RefundNo,
			ChannelRefundNo: res.ChannelRefundNo,
			RefundCents:     refund.RefundCents,
			RawPayload:      res.RawPayload,
			Now:             time.Now().UTC(),
		})
	}
	if res.Succeeded && u.publisher != nil {
		evt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderRefunded, input.ProductID, input.RequestID, messaging.ProductOrderRefundedPayload{
			RefundNo:        refund.RefundNo,
			OrderID:         refund.OrderID,
			OrderNo:         refund.OrderNo,
			UserID:          refund.UserID,
			UserCouponID:    refund.UserCouponID,
			RefundCents:     refund.RefundCents,
			OperatorAdminID: input.OperatorAdminID,
			Reason:          reason,
		})
		if evtErr == nil {
			pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			if pubErr := u.publisher.Publish(pubCtx, evt, input.QueueMode, input.ProductKey); pubErr != nil && u.logger != nil {
				u.logger.Warn("publish product.order.refunded failed (outbox fallback handles retry)",
					"product_id", input.ProductID, "order_no", refund.OrderNo, "refund_no", refund.RefundNo, "error", pubErr)
			}
		}
	}
	return refund, nil
}

// dispatchGatewayRefund 向对应收单渠道发起退款并返回通道受理结果（明确失败时返回错误以触发状态回滚）。
func (u *OrderUsecase) dispatchGatewayRefund(ctx context.Context, productID, orderID int, refund model.AdminOrderRefund, reason string) (paygateway.RefundResult, error) {
	if refund.PayChannel == sharedmodel.PayChannelCoupon {
		return paygateway.RefundResult{Channel: sharedmodel.PayChannelCoupon, Succeeded: true}, nil
	}
	if u.gateways == nil {
		return paygateway.RefundResult{}, model.NewError(model.ErrorUnavailable, "PAYMENT_GATEWAY_UNAVAILABLE", "支付网关未注册")
	}
	gw, err := u.gateways.Get(refund.PayChannel)
	if err != nil {
		return paygateway.RefundResult{}, err
	}
	ord, _ := u.orders.GetOrderDetail(ctx, productID, orderID)
	channelTradeNo := strings.TrimSpace(ord.ChannelTradeNo)
	channelOutTradeNo := strings.TrimSpace(ord.ChannelOutTradeNo)
	if channelTradeNo == "" && channelOutTradeNo == "" {
		return paygateway.RefundResult{}, model.NewError(model.ErrorConflict, "ORDER_TRADE_NO_MISSING", "该订单缺少渠道交易流水号与实付商户订单号，请先执行「同步支付状态」补齐")
	}
	creds := u.loadOrderRefundCredentials(ctx, productID, orderID)
	refundNotifyURL := ""
	if refund.PayChannel == sharedmodel.PayChannelWechat && creds != nil {
		var urlVars map[string]string
		if u.config != nil {
			urlVars = u.config.URLVars
		}
		refundNotifyURL = paygateway.RenderNotifyURL(
			urlVars,
			"{common_url}/webhooks/wechat/refund-notify/{account_code}/{product_id}",
			map[string]string{
				"account_code": creds.Code,
				"product_id":   fmt.Sprintf("%d", productID),
			},
		)
	}
	res, refErr := gw.InitiateRefund(ctx, paygateway.RefundRequest{
		RefundNo:       refund.RefundNo,
		OrderNo:        channelOutTradeNo,
		ChannelTradeNo: channelTradeNo,
		RefundCents:    refund.RefundCents,
		TotalCents:     ord.PaidCents,
		Reason:         reason,
		NotifyURL:      refundNotifyURL,
		Credentials:    creds,
	})
	if refErr != nil {
		if u.logger != nil {
			u.logger.Warn("paygateway initiate refund failed",
				"product_id", productID, "order_no", refund.OrderNo, "channel", refund.PayChannel, "error", refErr)
		}
		return paygateway.RefundResult{}, refErr
	}
	return res, nil
}

// loadOrderRefundCredentials 按订单固化的 pay_account_id 加载并解密原收单账号凭证。
func (u *OrderUsecase) loadOrderRefundCredentials(ctx context.Context, productID, orderID int) *paygateway.AccountCredentials {
	if u.accounts == nil || u.cipher == nil {
		return nil
	}
	ord, err := u.orders.GetOrderDetail(ctx, productID, orderID)
	if err != nil || ord.PayAccountID <= 0 {
		return nil
	}
	acc, err := u.accounts.GetAccountByID(ctx, ord.PayAccountID)
	if err != nil {
		return nil
	}
	creds, _ := u.cipher.DecryptAccountCredentials(paygateway.DecryptAccountInput{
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
	return creds
}

// RetryFulfill 对极端崩溃导致的滞留待履约或履约失败正式订单，重新投递 product.order.paid 异步履约事件。
func (u *OrderUsecase) RetryFulfill(ctx context.Context, productID int, productKey, queueMode string, orderID int, requestID string) (model.AdminOrder, error) {
	if orderID <= 0 {
		return model.AdminOrder{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "订单 ID 必须为正整数")
	}
	ord, err := u.orders.GetOrderDetail(ctx, productID, orderID)
	if err != nil {
		return model.AdminOrder{}, err
	}
	if ord.PayStatus != sharedmodel.OrderPayStatusPaid {
		return model.AdminOrder{}, model.NewError(model.ErrorConflict, "ORDER_NOT_PAID", "仅已支付未退款的订单允许重新触发履约")
	}
	if ord.FulfillStatus == sharedmodel.OrderFulfillStatusFulfilled || ord.FulfillStatus == sharedmodel.OrderFulfillStatusRevoked {
		return model.AdminOrder{}, model.NewError(model.ErrorConflict, "ORDER_ALREADY_FULFILLED", "该订单已完成履约或已回收，无需重复补发")
	}
	if u.publisher != nil {
		sourceID := 0
		deviceCode := ""
		deviceOS := 0
		if ord.Extra != nil {
			sourceID = ord.Extra.SourceID
			deviceCode = ord.Extra.DeviceCode
			deviceOS = ord.Extra.DeviceOS
		}
		evt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderPaid, productID, requestID, messaging.ProductOrderPaidPayload{
			OrderID:    ord.ID,
			OrderNo:    ord.OrderNo,
			UserID:     ord.UserID,
			PlanID:     ord.PlanID,
			PlanType:   ord.PlanType,
			SourceID:   sourceID,
			PaidCents:  ord.PaidCents,
			DeviceCode: deviceCode,
			DeviceOS:   deviceOS,
		})
		if evtErr == nil {
			pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			if pubErr := u.publisher.Publish(pubCtx, evt, queueMode, productKey); pubErr != nil && u.logger != nil {
				u.logger.Warn("republish product.order.paid failed (outbox fallback handles retry)",
					"product_id", productID, "order_no", ord.OrderNo, "error", pubErr)
			}
		}
	}
	return ord, nil
}

// SyncTempOrderPay 手动向第三方网关查询未支付临时单的实际收款状态，若已付款则自动转正并投递履约队列。
func (u *OrderUsecase) SyncTempOrderPay(ctx context.Context, productID int, productKey, queueMode string, tempOrderID int, requestID string) (model.AdminOrder, error) {
	if tempOrderID <= 0 {
		return model.AdminOrder{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "临时订单 ID 必须为正整数")
	}
	meta, err := u.orders.GetTempOrderPayMetaByID(ctx, productID, tempOrderID)
	if err != nil {
		return model.AdminOrder{}, err
	}
	channel := meta.LastPayChannel
	if channel <= 0 {
		channel = sharedmodel.PayChannelAlipay
	}
	if u.gateways == nil {
		return model.AdminOrder{}, model.NewError(model.ErrorUnavailable, "PAYMENT_GATEWAY_UNAVAILABLE", "支付网关未注册")
	}
	gw, err := u.gateways.Get(channel)
	if err != nil {
		return model.AdminOrder{}, model.NewError(model.ErrorInvalid, "PAYMENT_CHANNEL_NOT_SUPPORTED", "暂不支持同步该支付渠道")
	}
	creds, err := u.resolveTempOrderCredentials(ctx, productID, meta)
	if err != nil {
		return model.AdminOrder{}, err
	}
	queryOrderNo := gw.ExternalOrderNo(meta.OrderNo, meta.PaySeq)
	verified, err := gw.QueryPay(ctx, paygateway.QueryPayRequest{OrderNo: queryOrderNo, Credentials: creds})
	if err != nil {
		return model.AdminOrder{}, model.NewError(model.ErrorConflict, "ORDER_NOT_PAID_YET", "三方支付网关查询结果：该笔临时订单尚未支付成功")
	}
	mchID := strings.TrimSpace(verified.MchID)
	if mchID == "" {
		mchID = strings.TrimSpace(creds.MchID)
	}
	ord, alreadyPaid, err := u.orders.SettleTempOrder(ctx, productID, commercerepo.AdminSettleTempOrderInput{
		OrderNo:           verified.OrderNo,
		PayChannel:        verified.Channel,
		PayAccountID:      creds.AccountID,
		PayMchID:          mchID,
		ChannelTradeNo:    verified.ChannelTradeNo,
		ChannelOutTradeNo: verified.OutTradeNo,
		PaidCents:         verified.PaidCents,
		PaidAt:            verified.PaidAt,
		PayNotifyRaw:      verified.RawPayload,
	})
	if err != nil {
		return model.AdminOrder{}, err
	}
	if !alreadyPaid && u.publisher != nil {
		u.publishOrderPaidEvent(ctx, productID, productKey, queueMode, ord, requestID)
	}
	return ord, nil
}

// resolveTempOrderCredentials 解析临时单手动查单所需的收单账号凭证（优先使用绑定的 pay_account_id）。
func (u *OrderUsecase) resolveTempOrderCredentials(ctx context.Context, productID int, meta commercerepo.AdminTempOrderPayMeta) (*paygateway.AccountCredentials, error) {
	if u.accounts == nil || u.cipher == nil {
		return nil, model.NewError(model.ErrorUnavailable, "PAYMENT_CHANNEL_NOT_CONFIGURED", "支付账号池尚未初始化")
	}
	var acc *model.AdminPaymentAccountRecord
	var err error
	if meta.PayAccountID > 0 {
		acc, err = u.accounts.GetAccountByID(ctx, meta.PayAccountID)
	} else {
		code := strings.TrimSpace(meta.AlipayMchCode)
		if meta.LastPayChannel == sharedmodel.PayChannelWechat {
			code = strings.TrimSpace(meta.WechatMchCode)
			if code == "" {
				if setting, setErr := u.accounts.GetProductPaymentChannels(ctx, productID); setErr == nil {
					code = strings.TrimSpace(setting.Wechat.DefaultAccountCode)
				}
			}
		} else if code == "" {
			if setting, setErr := u.accounts.GetProductPaymentChannels(ctx, productID); setErr == nil {
				code = strings.TrimSpace(setting.Alipay.DefaultAccountCode)
			}
		}
		if code == "" {
			return nil, model.NewError(model.ErrorInvalid, "PAYMENT_CHANNEL_NOT_CONFIGURED", "未找到该临时单关联的支付收单账号")
		}
		acc, err = u.accounts.GetAccountByCode(ctx, code)
	}
	if err != nil {
		return nil, err
	}
	return u.cipher.DecryptAccountCredentials(paygateway.DecryptAccountInput{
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
}

// publishOrderPaidEvent 投递 product.order.paid 异步履约事件供后台手动查单同步与滞留单补发复用。
func (u *OrderUsecase) publishOrderPaidEvent(ctx context.Context, productID int, productKey, queueMode string, ord model.AdminOrder, requestID string) {
	sourceID, deviceCode, deviceOS := 0, "", 0
	if ord.Extra != nil {
		sourceID = ord.Extra.SourceID
		deviceCode = ord.Extra.DeviceCode
		deviceOS = ord.Extra.DeviceOS
	}
	evt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderPaid, productID, requestID, messaging.ProductOrderPaidPayload{
		OrderID:    ord.ID,
		OrderNo:    ord.OrderNo,
		UserID:     ord.UserID,
		PlanID:     ord.PlanID,
		PlanType:   ord.PlanType,
		SourceID:   sourceID,
		PaidCents:  ord.PaidCents,
		DeviceCode: deviceCode,
		DeviceOS:   deviceOS,
	})
	if evtErr == nil {
		pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_ = u.publisher.Publish(pubCtx, evt, queueMode, productKey)
	}
}

// ListRefunds 分页查询指定产品下的订单退款记录列表。
func (u *OrderUsecase) ListRefunds(ctx context.Context, productID int, filter model.AdminOrderRefundListFilter, page model.Page) ([]model.AdminOrderRefund, int, error) {
	return u.orders.ListRefunds(ctx, productID, filter, page.Normalize())
}

// GetPaymentCallbackSetting 读取当前产品全局统一的支付/退款回调设置。
func (u *OrderUsecase) GetPaymentCallbackSetting(ctx context.Context, productID int) (sharedmodel.PaymentCallbackSetting, error) {
	return u.orders.GetPaymentCallbackSetting(ctx, productID)
}

// SavePaymentCallbackSetting 校验并保存当前产品全局统一的支付/退款回调地址与签名密钥（留空或掩码值保留原有密钥）。
func (u *OrderUsecase) SavePaymentCallbackSetting(ctx context.Context, productID int, setting sharedmodel.PaymentCallbackSetting, operatorAdminID int) (sharedmodel.PaymentCallbackSetting, error) {
	setting = sharedmodel.NormalizePaymentCallbackSetting(setting)
	if setting.SignSecret == "" || sharedmodel.IsMaskedSignSecret(setting.SignSecret) {
		if existing, getErr := u.orders.GetPaymentCallbackSetting(ctx, productID); getErr == nil {
			setting.SignSecret = existing.SignSecret
		}
	}
	if msg := sharedmodel.ValidatePaymentCallbackSetting(setting); msg != "" {
		return sharedmodel.PaymentCallbackSetting{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", msg)
	}
	return u.orders.SavePaymentCallbackSetting(ctx, productID, setting, operatorAdminID)
}

// ListCallbacks 分页查询订单支付/退款外部回调通知任务列表。
func (u *OrderUsecase) ListCallbacks(ctx context.Context, productID int, filter model.AdminOrderCallbackListFilter, page model.Page) ([]model.AdminOrderCallback, int, error) {
	return u.orders.ListCallbacks(ctx, productID, filter, page.Normalize())
}

// RetryCallback 将指定回调任务重置为待发送状态并投递至回调队列立即重新推送。
func (u *OrderUsecase) RetryCallback(ctx context.Context, productID int, productKey, queueMode string, callbackID int, requestID string) (model.AdminOrderCallback, error) {
	if callbackID <= 0 {
		return model.AdminOrderCallback{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "回调任务 ID 必须为正整数")
	}
	updated, err := u.orders.ResetCallbackForRetry(ctx, productID, callbackID, time.Now().UTC())
	if err != nil {
		return model.AdminOrderCallback{}, err
	}
	if u.publisher != nil {
		evt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderCallbackRequested, productID, requestID, messaging.ProductOrderCallbackPayload{
			CallbackID: updated.ID,
			OrderNo:    updated.OrderNo,
			EventType:  updated.EventType,
		})
		if evtErr == nil {
			pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			if pubErr := u.publisher.Publish(pubCtx, evt, queueMode, productKey); pubErr != nil && u.logger != nil {
				u.logger.Warn("publish product.order.callback_requested failed",
					"product_id", productID, "callback_id", updated.ID, "error", pubErr)
			}
		}
	}
	return updated, nil
}
