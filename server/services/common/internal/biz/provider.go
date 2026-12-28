// Package biz 负责公共网关服务的第三方回调验签、入账、跨渠道重复付款退回与事件发布编排。
package biz

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/wire"
	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/pkg/paygateway"
	"project.com/pkg/paygateway/alipay"
	"project.com/services/common/internal/repository"
	commonmodel "project.com/services/common/model"
)

// EventPublisher 定义公共网关服务向 RabbitMQ（带主库 Outbox 兜底）发布订单事件的窄接口。
type EventPublisher interface {
	Publish(ctx context.Context, event messaging.Event, queueMode, productKey string) error
}

// WebhookUsecase 编排第三方支付与退款异步通知的 5 重防伪校验、状态流转与跨渠道双付防护。
type WebhookUsecase struct {
	config    *conf.Configs
	repo      repository.WebhookRepository
	gateways  *paygateway.Registry
	cipher    *paygateway.SecretCipher
	publisher EventPublisher
	logger    *slog.Logger
}

// NewWebhookUsecase 创建第三方异步回调业务用例实例。
func NewWebhookUsecase(
	config *conf.Configs,
	repo repository.WebhookRepository,
	gateways *paygateway.Registry,
	cipher *paygateway.SecretCipher,
	publisher EventPublisher,
	logger *slog.Logger,
) *WebhookUsecase {
	return &WebhookUsecase{
		config:    config,
		repo:      repo,
		gateways:  gateways,
		cipher:    cipher,
		publisher: publisher,
		logger:    logger,
	}
}

// HandlePaymentNotify 分发第三方支付或退款异步通知，返回符合原渠道协议的响应内容。
func (u *WebhookUsecase) HandlePaymentNotify(ctx context.Context, req commonmodel.WebhookNotifyRequest) (commonmodel.WebhookNotifyResult, error) {
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	switch provider {
	case "alipay":
		return u.handleAlipayNotify(ctx, req)
	default:
		return textResp(404, "unsupported provider"), commonmodel.ErrUnsupportedProvider
	}
}

// handleAlipayNotify 执行支付宝异步通知 5 重校验、统一转正、退款确认及跨渠道双付自动原路退回。
func (u *WebhookUsecase) handleAlipayNotify(ctx context.Context, req commonmodel.WebhookNotifyRequest) (commonmodel.WebhookNotifyResult, error) {
	meta, _, err := alipay.ParseNotifyMeta(req.Body)
	if err != nil {
		return textResp(400, "failure"), err
	}
	acc, err := u.resolveAlipayAccount(ctx, req.AccountCode, meta)
	if err != nil {
		u.logWarn("alipay webhook account not found", "account_code", req.AccountCode, "app_id", meta.AppID, "error", err)
		return textResp(400, "failure"), err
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
		return textResp(500, "failure"), err
	}
	gw, err := u.gateways.Get(sharedmodel.PayChannelAlipay)
	if err != nil {
		return textResp(500, "failure"), err
	}

	isRefundNotify := req.IsRefund || (meta.TradeStatus == "TRADE_CLOSED" && strings.TrimSpace(meta.RefundFee) != "")
	if isRefundNotify {
		return u.handleAlipayRefundNotify(ctx, gw, creds, req, meta.ProductID)
	}
	return u.handleAlipayPayNotify(ctx, gw, creds, req, meta.ProductID)
}

// handleAlipayPayNotify 验签支付宝支付通知、执行产品子库转正事务、防跨渠道双付并发布履约事件。
func (u *WebhookUsecase) handleAlipayPayNotify(
	ctx context.Context,
	gw paygateway.Gateway,
	creds *paygateway.AccountCredentials,
	req commonmodel.WebhookNotifyRequest,
	productID int,
) (commonmodel.WebhookNotifyResult, error) {
	ev, err := gw.VerifyPayNotify(ctx, paygateway.NotifyInput{Headers: req.Headers, Body: req.Body, Credentials: creds})
	if err != nil {
		if errors.Is(err, paygateway.ErrNotifyIgnored) {
			return textResp(200, "success"), nil
		}
		u.logWarn("alipay pay notify verify failed", "account_code", creds.Code, "error", err)
		return textResp(400, "failure"), commonmodel.ErrInvalidWebhookSignature
	}
	if productID <= 0 {
		productID = alipay.DecodePassback(ev.PassbackParams).ProductID
	}
	if productID <= 0 {
		u.logError("alipay pay notify missing product_id in passback_params", "order_no", ev.OrderNo, "trade_no", ev.ChannelTradeNo)
		return textResp(200, "success"), nil
	}

	settled, err := u.repo.SettleTempOrder(ctx, productID, commonmodel.SettleInput{
		OrderNo:        ev.OrderNo,
		PayChannel:     ev.Channel,
		PayAccountID:   creds.AccountID,
		ChannelTradeNo: ev.ChannelTradeNo,
		PaidCents:      ev.PaidCents,
		PaidAt:         ev.PaidAt,
		PayNotifyRaw:   ev.RawPayload,
	})
	if err != nil {
		if errors.Is(err, commonmodel.ErrTempOrderNotFound) {
			u.logError("order.late_notify_after_purge", "product_id", productID, "order_no", ev.OrderNo, "trade_no", ev.ChannelTradeNo, "paid_cents", ev.PaidCents)
			return textResp(200, "success"), nil
		}
		u.logError("alipay pay notify settle failed", "product_id", productID, "order_no", ev.OrderNo, "error", err)
		return textResp(500, "failure"), err
	}

	if settled.DuplicateCrossChannel {
		u.handleDuplicateCrossChannelPayment(ctx, gw, creds, productID, ev, settled)
		return textResp(200, "success"), nil
	}
	if !settled.AlreadyPaid {
		u.publishOrderPaid(ctx, productID, settled)
	}
	return textResp(200, "success"), nil
}

// handleDuplicateCrossChannelPayment 记录跨渠道重复付款最高级别资金告警并自动触发第二笔款项原路全额退回。
func (u *WebhookUsecase) handleDuplicateCrossChannelPayment(
	ctx context.Context,
	gw paygateway.Gateway,
	creds *paygateway.AccountCredentials,
	productID int,
	ev paygateway.VerifiedPayEvent,
	settled commonmodel.SettleResult,
) {
	u.logError("order.duplicate_payment_detected",
		"product_id", productID,
		"order_no", ev.OrderNo,
		"existing_channel", settled.ExistingPayChannel,
		"existing_trade_no", settled.ExistingTradeNo,
		"duplicate_channel", ev.Channel,
		"duplicate_trade_no", ev.ChannelTradeNo,
		"duplicate_cents", ev.PaidCents,
	)
	refundNo := sharedmodel.GenerateRefundNo(time.Now().UTC())
	refundCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, refErr := gw.InitiateRefund(refundCtx, paygateway.RefundRequest{
		RefundNo:       refundNo,
		OrderNo:        ev.OrderNo,
		ChannelTradeNo: ev.ChannelTradeNo,
		RefundCents:    ev.PaidCents,
		Reason:         "系统检测到跨渠道重复付款自动原路退回",
		Credentials:    creds,
	}); refErr != nil {
		u.logError("order.duplicate_payment_auto_refund_failed",
			"product_id", productID, "order_no", ev.OrderNo, "duplicate_trade_no", ev.ChannelTradeNo, "error", refErr)
	}
}

// handleAlipayRefundNotify 验签支付宝退款异步通知并投递 product.order.refunded 事件。
func (u *WebhookUsecase) handleAlipayRefundNotify(
	ctx context.Context,
	gw paygateway.Gateway,
	creds *paygateway.AccountCredentials,
	req commonmodel.WebhookNotifyRequest,
	productID int,
) (commonmodel.WebhookNotifyResult, error) {
	ev, err := gw.VerifyRefundNotify(ctx, paygateway.NotifyInput{Headers: req.Headers, Body: req.Body, Credentials: creds})
	if err != nil {
		if errors.Is(err, paygateway.ErrNotifyIgnored) {
			return textResp(200, "success"), nil
		}
		return textResp(400, "failure"), commonmodel.ErrInvalidWebhookSignature
	}
	if productID <= 0 {
		productID = alipay.DecodePassback(ev.PassbackParams).ProductID
	}
	if productID <= 0 {
		return textResp(200, "success"), nil
	}
	confirmed, err := u.repo.ConfirmAsyncRefund(ctx, productID, commonmodel.RefundConfirmInput{
		RefundNo:        ev.RefundNo,
		OrderNo:         ev.OrderNo,
		ChannelRefundNo: ev.ChannelRefundNo,
		RawPayload:      ev.RawPayload,
		Now:             time.Now().UTC(),
	})
	if err != nil {
		u.logWarn("alipay refund notify confirm failed", "product_id", productID, "order_no", ev.OrderNo, "error", err)
		return textResp(200, "success"), nil
	}
	if !confirmed.AlreadyFinished {
		u.publishOrderRefunded(ctx, productID, confirmed)
	}
	return textResp(200, "success"), nil
}

// resolveAlipayAccount 按 URL account_code -> passback_params account_id -> app_id 优先级定位支付宝账号。
func (u *WebhookUsecase) resolveAlipayAccount(ctx context.Context, accountCode string, meta alipay.NotifyMeta) (*commonmodel.AccountRecord, error) {
	if code := strings.TrimSpace(accountCode); code != "" {
		return u.repo.GetAccountByCode(ctx, code)
	}
	if meta.AccountID > 0 {
		return u.repo.GetAccountByID(ctx, meta.AccountID)
	}
	if meta.AppID != "" {
		return u.repo.FindEnabledAccountByProviderAndAppID(ctx, sharedmodel.PayChannelAlipay, meta.AppID)
	}
	return nil, commonmodel.ErrPaymentAccountNotFound
}

// publishOrderPaid 向 RabbitMQ 投递支付成功履约事件（含主库 Outbox 失败兜底）。
func (u *WebhookUsecase) publishOrderPaid(ctx context.Context, productID int, settled commonmodel.SettleResult) {
	if u.publisher == nil {
		return
	}
	route, err := u.repo.GetProductRoute(ctx, productID)
	if err != nil {
		u.logWarn("load product route for paid event failed", "product_id", productID, "error", err)
		return
	}
	evt, err := messaging.NewProductEvent(messaging.EventProductOrderPaid, productID, "webhook", messaging.ProductOrderPaidPayload{
		OrderID:    settled.OrderID,
		OrderNo:    settled.OrderNo,
		UserID:     settled.UserID,
		PlanID:     settled.PlanID,
		PlanType:   settled.PlanType,
		SourceID:   settled.SourceID,
		PaidCents:  settled.PaidCents,
		DeviceCode: settled.DeviceCode,
		DeviceOS:   settled.DeviceOS,
	})
	if err != nil {
		return
	}
	pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if pubErr := u.publisher.Publish(pubCtx, evt, route.QueueMode, route.Key); pubErr != nil {
		u.logWarn("publish product.order.paid from webhook failed", "product_id", productID, "order_no", settled.OrderNo, "error", pubErr)
	}
}

// publishOrderRefunded 向 RabbitMQ 投递退款完成事件以驱动退券、会员回收与业务子系统回调。
func (u *WebhookUsecase) publishOrderRefunded(ctx context.Context, productID int, confirmed commonmodel.RefundConfirmResult) {
	if u.publisher == nil {
		return
	}
	route, err := u.repo.GetProductRoute(ctx, productID)
	if err != nil {
		return
	}
	evt, err := messaging.NewProductEvent(messaging.EventProductOrderRefunded, productID, "webhook", messaging.ProductOrderRefundedPayload{
		RefundNo:        confirmed.RefundNo,
		OrderID:         confirmed.OrderID,
		OrderNo:         confirmed.OrderNo,
		UserID:          confirmed.UserID,
		UserCouponID:    confirmed.UserCouponID,
		RefundCents:     confirmed.RefundCents,
		OperatorAdminID: confirmed.OperatorAdminID,
		Reason:          confirmed.Reason,
	})
	if err != nil {
		return
	}
	pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	_ = u.publisher.Publish(pubCtx, evt, route.QueueMode, route.Key)
}

// textResp 构造纯文本协议响应对象。
func textResp(status int, body string) commonmodel.WebhookNotifyResult {
	return commonmodel.WebhookNotifyResult{HTTPStatus: status, ContentType: "text/plain; charset=utf-8", Body: body}
}

// logWarn 安全记录警告级别结构化日志。
func (u *WebhookUsecase) logWarn(msg string, args ...any) {
	if u.logger != nil {
		u.logger.Warn(msg, args...)
	}
}

// logError 安全记录错误级别结构化日志。
func (u *WebhookUsecase) logError(msg string, args ...any) {
	if u.logger != nil {
		u.logger.Error(msg, args...)
	}
}

// ProviderSet 暴露 common 服务业务层 Wire 依赖注入集合。
var ProviderSet = wire.NewSet(NewWebhookUsecase)
