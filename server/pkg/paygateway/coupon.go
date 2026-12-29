package paygateway

import (
	"context"
	"fmt"
	"time"

	sharedmodel "project.com/model"
)

// CouponFreeGateway 实现优惠券/0元免付通道（PayChannelCoupon=1），校验应付为 0 后同步确认支付与退款。
type CouponFreeGateway struct{}

// NewCouponFreeGateway 构造优惠券/0元免付策略实现。
func NewCouponFreeGateway() *CouponFreeGateway {
	return &CouponFreeGateway{}
}

// DefaultRegistry 返回预注册内置免付通道的默认策略路由器，供 Wire 直接注入。
func DefaultRegistry() *Registry {
	return NewRegistry(NewCouponFreeGateway())
}

// Channel 返回优惠券/0元免付对应的共享支付通道枚举值。
func (g *CouponFreeGateway) Channel() int {
	return sharedmodel.PayChannelCoupon
}

// ExternalOrderNo 免付通道不提交外部渠道，直接返回原主订单号。
func (g *CouponFreeGateway) ExternalOrderNo(orderNo string, _ int) string {
	return orderNo
}

// InternalOrderNo 免付通道单号无后缀，直接返回原订单号。
func (g *CouponFreeGateway) InternalOrderNo(externalNo string) string {
	return externalNo
}

// EncodeCallbackContext 免付通道无外部回调透传，返回空串。
func (g *CouponFreeGateway) EncodeCallbackContext(_, _ int) string {
	return ""
}

// DecodeCallbackContext 免付通道无外部回调透传，返回空上下文。
func (g *CouponFreeGateway) DecodeCallbackContext(_ string) CallbackContext {
	return CallbackContext{}
}

// InitiatePay 校验应付金额必须为 0，并直接返回同步已支付意图。
func (g *CouponFreeGateway) InitiatePay(_ context.Context, req PayRequest) (PayIntent, error) {
	if req.PayableCents != 0 {
		return PayIntent{}, fmt.Errorf("%w: coupon/free channel requires payable_cents=0, got %d", ErrInvalidPayAmount, req.PayableCents)
	}
	now := time.Now().UTC()
	return PayIntent{
		Channel:      sharedmodel.PayChannelCoupon,
		Paid:         true,
		PaidAt:       now,
		ClientParams: map[string]any{},
		RawPayload:   map[string]any{"channel": "coupon_free", "orderNo": req.OrderNo},
	}, nil
}

// VerifyPayNotify 优惠券/0元免付为站内同步通道，不接受外部三方支付回调。
func (g *CouponFreeGateway) VerifyPayNotify(_ context.Context, _ NotifyInput) (VerifiedPayEvent, error) {
	return VerifiedPayEvent{}, fmt.Errorf("%w: coupon channel has no external pay notify", ErrChannelNotSupported)
}

// InitiateRefund 校验免付单退款现金金额为 0，并直接返回同步退款受理成功结果（优惠券原路退回由异步队列完成）。
func (g *CouponFreeGateway) InitiateRefund(_ context.Context, req RefundRequest) (RefundResult, error) {
	if req.RefundCents != 0 {
		return RefundResult{}, fmt.Errorf("%w: coupon/free channel requires refund_cents=0, got %d", ErrInvalidPayAmount, req.RefundCents)
	}
	now := time.Now().UTC()
	return RefundResult{
		Channel:    sharedmodel.PayChannelCoupon,
		Succeeded:  true,
		RefundedAt: now,
		RawPayload: map[string]any{"channel": "coupon_free", "refundNo": req.RefundNo},
	}, nil
}

// VerifyRefundNotify 优惠券/0元免付为站内同步通道，不接受外部三方退款回调。
func (g *CouponFreeGateway) VerifyRefundNotify(_ context.Context, _ NotifyInput) (VerifiedRefundEvent, error) {
	return VerifiedRefundEvent{}, fmt.Errorf("%w: coupon channel has no external refund notify", ErrChannelNotSupported)
}

// QueryPay 优惠券/0元免付为站内同步通道，不支持外部查单。
func (g *CouponFreeGateway) QueryPay(_ context.Context, _ QueryPayRequest) (VerifiedPayEvent, error) {
	return VerifiedPayEvent{}, fmt.Errorf("%w: coupon channel does not support external query", ErrChannelNotSupported)
}

// ClosePay 优惠券/0元免付无需关闭外部待付交易，直接返回成功。
func (g *CouponFreeGateway) ClosePay(_ context.Context, _ ClosePayRequest) error {
	return nil
}

// QueryRefund 优惠券/0元免付为站内同步通道，不支持外部退款查单。
func (g *CouponFreeGateway) QueryRefund(_ context.Context, _ QueryRefundRequest) (VerifiedRefundEvent, error) {
	return VerifiedRefundEvent{}, fmt.Errorf("%w: coupon channel does not support external refund query", ErrChannelNotSupported)
}
