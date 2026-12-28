// Package paygateway 提供厂商无关的统一支付与退款通道策略抽象及路由器，解耦订单状态机与具体收单渠道实现。
package paygateway

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	sharedmodel "project.com/model"
)

var (
	// ErrChannelNotSupported 表示目标支付通道尚未在策略路由器中注册实现。
	ErrChannelNotSupported = errors.New("payment channel not supported")
	// ErrInvalidPayAmount 表示当前请求金额不符合目标支付通道的收款约束（如免付通道要求应付金额为 0）。
	ErrInvalidPayAmount = errors.New("invalid payable amount for payment channel")
)

// PayRequest 描述向指定支付通道发起下单/收款所需的统一业务入参。
type PayRequest struct {
	OrderNo       string
	UserID        int
	PlanName      string
	Currency      string
	PayableCents  int64
	ClientIP      string
	PaymentConfig sharedmodel.PlanPaymentConfig
	Extra         map[string]any
}

// PayIntent 描述支付通道返回的收单结果（同步通道直接标记 Paid=true，异步通道返回唤起参数）。
type PayIntent struct {
	Channel        int
	Paid           bool
	ChannelTradeNo string
	PaidAt         time.Time
	ClientParams   map[string]any
	RawPayload     map[string]any
}

// NotifyInput 描述外部支付或退款异步回调的原始 HTTP 请求报文。
type NotifyInput struct {
	Headers map[string]string
	Body    []byte
}

// VerifiedPayEvent 描述通过三方通道验签后的标准支付成功事实。
type VerifiedPayEvent struct {
	Channel        int
	OrderNo        string
	ChannelTradeNo string
	PaidCents      int64
	PaidAt         time.Time
	RawPayload     map[string]any
}

// RefundRequest 描述向指定支付通道发起退款所需的统一业务入参。
type RefundRequest struct {
	RefundNo       string
	OrderNo        string
	ChannelTradeNo string
	RefundCents    int64
	Reason         string
	PaymentConfig  sharedmodel.PlanPaymentConfig
}

// RefundResult 描述支付通道返回的退款受理或完成结果。
type RefundResult struct {
	Channel         int
	Succeeded       bool
	ChannelRefundNo string
	RefundedAt      time.Time
	RawPayload      map[string]any
}

// VerifiedRefundEvent 描述通过三方通道验签后的标准退款成功事实。
type VerifiedRefundEvent struct {
	Channel         int
	RefundNo        string
	OrderNo         string
	ChannelRefundNo string
	RefundCents     int64
	RefundedAt      time.Time
	RawPayload      map[string]any
}

// Gateway 定义单个支付/退款渠道必须实现的统一策略接口。
type Gateway interface {
	Channel() int
	InitiatePay(ctx context.Context, req PayRequest) (PayIntent, error)
	VerifyPayNotify(ctx context.Context, input NotifyInput) (VerifiedPayEvent, error)
	InitiateRefund(ctx context.Context, req RefundRequest) (RefundResult, error)
	VerifyRefundNotify(ctx context.Context, input NotifyInput) (VerifiedRefundEvent, error)
}

// Registry 按整数支付通道枚举管理与路由全部已注册的 Gateway 策略实现（并发只读安全）。
type Registry struct {
	mu       sync.RWMutex
	gateways map[int]Gateway
}

// NewRegistry 创建支付通道策略路由器并注册初始通道列表。
func NewRegistry(initial ...Gateway) *Registry {
	reg := &Registry{gateways: make(map[int]Gateway, len(initial))}
	for _, gw := range initial {
		if gw != nil {
			reg.Register(gw)
		}
	}
	return reg
}

// Register 注册或覆盖指定支付通道的策略实现。
func (r *Registry) Register(gw Gateway) {
	if gw == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gateways[gw.Channel()] = gw
}

// Get 按支付通道枚举获取对应策略实现，未注册时返回 ErrChannelNotSupported。
func (r *Registry) Get(channel int) (Gateway, error) {
	r.mu.RLock()
	gw, ok := r.gateways[channel]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: channel=%d", ErrChannelNotSupported, channel)
	}
	return gw, nil
}
