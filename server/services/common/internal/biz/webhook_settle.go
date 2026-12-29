package biz

import (
	"context"
	"errors"
	"strings"
	"time"

	"project.com/pkg/paygateway"
	commonmodel "project.com/services/common/model"
)

// settleVerifiedPayInput 封装跨渠道验签支付通知统一入账编排所需入参。
type settleVerifiedPayInput struct {
	Gateway   paygateway.Gateway
	Creds     *paygateway.AccountCredentials
	Event     paygateway.VerifiedPayEvent
	ProductID int
	OKResp    commonmodel.WebhookNotifyResult
	FailResp  commonmodel.WebhookNotifyResult
}

// settleVerifiedPay 统一执行跨渠道验签后的入账、重复付款复制建单日志与 product.order.paid 异步投递。
func (u *WebhookUsecase) settleVerifiedPay(ctx context.Context, in settleVerifiedPayInput) (commonmodel.WebhookNotifyResult, error) {
	productID := in.ProductID
	ev := in.Event
	if productID <= 0 {
		productID = in.Gateway.DecodeCallbackContext(ev.PassbackParams).ProductID
	}
	if productID <= 0 {
		u.logError("pay notify missing product_id in context/path", "channel", ev.Channel, "order_no", ev.OrderNo, "trade_no", ev.ChannelTradeNo)
		return in.OKResp, nil
	}
	mchID := strings.TrimSpace(ev.MchID)
	if mchID == "" {
		mchID = strings.TrimSpace(in.Creds.MchID)
	}
	settled, err := u.repo.SettleTempOrder(ctx, productID, commonmodel.SettleInput{
		OrderNo:           ev.OrderNo,
		PayChannel:        ev.Channel,
		PayAccountID:      in.Creds.AccountID,
		PayMchID:          mchID,
		ChannelTradeNo:    ev.ChannelTradeNo,
		ChannelOutTradeNo: ev.OutTradeNo,
		PaidCents:         ev.PaidCents,
		PaidAt:            ev.PaidAt,
		PayNotifyRaw:      ev.RawPayload,
	})
	if err != nil {
		if errors.Is(err, commonmodel.ErrTempOrderNotFound) {
			u.logError("order.late_notify_after_purge", "product_id", productID, "order_no", ev.OrderNo, "trade_no", ev.ChannelTradeNo, "paid_cents", ev.PaidCents)
			return in.OKResp, nil
		}
		u.logError("pay notify settle failed", "channel", ev.Channel, "product_id", productID, "order_no", ev.OrderNo, "error", err)
		return in.FailResp, err
	}
	if settled.DuplicateOrderCreated {
		u.logWarn("order.duplicate_payment_order_created",
			"product_id", productID,
			"source_order_no", settled.SourceOrderNo,
			"new_order_no", settled.OrderNo,
			"pay_channel", ev.Channel,
			"channel_trade_no", ev.ChannelTradeNo,
			"channel_out_trade_no", ev.OutTradeNo,
			"paid_cents", ev.PaidCents,
		)
	}
	if !settled.AlreadyPaid {
		u.publishOrderPaid(ctx, productID, settled)
	}
	return in.OKResp, nil
}

// settleVerifiedRefundInput 封装跨渠道验签退款通知统一编排所需入参。
type settleVerifiedRefundInput struct {
	Gateway   paygateway.Gateway
	Event     paygateway.VerifiedRefundEvent
	ProductID int
	OKResp    commonmodel.WebhookNotifyResult
	FailResp  commonmodel.WebhookNotifyResult
}

// settleVerifiedRefund 统一处理跨渠道异步退款终态确认（成功推进并投递回收事件；失败回滚订单状态允许重试；瞬时故障返回 FailResp 触发渠道重试）。
func (u *WebhookUsecase) settleVerifiedRefund(ctx context.Context, in settleVerifiedRefundInput) (commonmodel.WebhookNotifyResult, error) {
	productID := in.ProductID
	ev := in.Event
	if productID <= 0 {
		productID = in.Gateway.DecodeCallbackContext(ev.PassbackParams).ProductID
	}
	if productID <= 0 {
		u.logError("refund notify missing product_id", "channel", ev.Channel, "order_no", ev.OrderNo, "refund_no", ev.RefundNo)
		return in.OKResp, nil
	}
	if ev.Failed {
		actualOrderNo, abortErr := u.repo.AbortAsyncRefund(ctx, productID, commonmodel.RefundAbortInput{
			RefundNo:   ev.RefundNo,
			OrderNo:    ev.OrderNo,
			FailReason: ev.FailReason,
			Now:        time.Now().UTC(),
		})
		if abortErr != nil {
			if errors.Is(abortErr, commonmodel.ErrOrderRefundNotFound) {
				u.logWarn("refund notify abort record not found", "product_id", productID, "order_no", ev.OrderNo, "refund_no", ev.RefundNo)
				return in.OKResp, nil
			}
			u.logError("refund notify abort rollback failed", "product_id", productID, "order_no", ev.OrderNo, "refund_no", ev.RefundNo, "error", abortErr)
			return in.FailResp, abortErr
		}
		if actualOrderNo == "" {
			actualOrderNo = ev.OrderNo
		}
		u.logWarn("order.async_refund_failed_rolled_back", "product_id", productID, "order_no", actualOrderNo, "refund_no", ev.RefundNo, "reason", ev.FailReason)
		return in.OKResp, nil
	}
	confirmed, err := u.repo.ConfirmAsyncRefund(ctx, productID, commonmodel.RefundConfirmInput{
		RefundNo:        ev.RefundNo,
		OrderNo:         ev.OrderNo,
		ChannelRefundNo: ev.ChannelRefundNo,
		RawPayload:      ev.RawPayload,
		Now:             time.Now().UTC(),
	})
	if err != nil {
		if errors.Is(err, commonmodel.ErrOrderRefundNotFound) {
			u.logWarn("refund notify confirm record not found", "product_id", productID, "order_no", ev.OrderNo, "refund_no", ev.RefundNo)
			return in.OKResp, nil
		}
		u.logError("refund notify confirm failed", "product_id", productID, "order_no", ev.OrderNo, "refund_no", ev.RefundNo, "error", err)
		return in.FailResp, err
	}
	if !confirmed.AlreadyFinished {
		u.publishOrderRefunded(ctx, productID, confirmed)
	}
	return in.OKResp, nil
}
