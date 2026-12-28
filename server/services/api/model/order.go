package model

import "time"

// OrderPreviewInput 描述单套餐下单前试算（含可选优惠券与子系统自定义改价）的业务入参。
type OrderPreviewInput struct {
	UserID           int
	PlanID           int
	UserCouponID     int
	CustomPriceCents *int64
	IsInternal       bool
}

// OrderPreviewResult 描述单套餐试算后的价格明细与是否支持 0 元/优惠券免付标识。
type OrderPreviewResult struct {
	PlanID           int    `json:"planId"`
	PlanType         int    `json:"planType"`
	PlanName         string `json:"planName"`
	Currency         string `json:"currency"`
	PlanPriceCents   int64  `json:"planPriceCents"`
	OrderAmountCents int64  `json:"orderAmountCents"`
	DiscountCents    int64  `json:"discountCents"`
	PayableCents     int64  `json:"payableCents"`
	IsCustomPrice    bool   `json:"isCustomPrice"`
	CanFreePay       bool   `json:"canFreePay"`
}

// OrderCreateInput 描述创建单套餐未支付临时订单所需的完整入参（支持普通 C 端与 sysKey 子系统改价/自定义回调）。
type OrderCreateInput struct {
	UserID           int
	PlanID           int
	UserCouponID     int
	CustomPriceCents *int64
	BizOrderNo       string
	ClientRequestID  string
	NotifyURL        string
	Params           map[string]any
	SourceName       string
	DeviceCode       string
	DeviceOS         int
	ClientIP         string
	UserAgent        string
	IsInternal       bool
	SourceClient     string
}

// ClientOrderView 描述面向 C 端与子系统返回的统一订单视图（兼容未支付临时单与已支付正式单）。
type ClientOrderView struct {
	ID               int            `json:"id"`
	OrderNo          string         `json:"orderNo"`
	BizOrderNo       string         `json:"bizOrderNo,omitempty"`
	IsTemp           bool           `json:"isTemp"`
	PlanID           int            `json:"planId"`
	PlanType         int            `json:"planType"`
	PlanName         string         `json:"planName"`
	Currency         string         `json:"currency"`
	IsCustomPrice    bool           `json:"isCustomPrice"`
	PlanPriceCents   int64          `json:"planPriceCents"`
	OrderAmountCents int64          `json:"orderAmountCents"`
	DiscountCents    int64          `json:"discountCents"`
	PayableCents     int64          `json:"payableCents"`
	PaidCents        int64          `json:"paidCents"`
	UserCouponID     int            `json:"userCouponId"`
	PayChannel       int            `json:"payChannel"`
	PayStatus        int            `json:"payStatus"`
	FulfillStatus    int            `json:"fulfillStatus"`
	Params           map[string]any `json:"params"`
	ExpireAt         *time.Time     `json:"expireAt,omitempty"`
	CreatedAt        time.Time      `json:"createdAt"`
	PaidAt           *time.Time     `json:"paidAt,omitempty"`
	FulfilledAt      *time.Time     `json:"fulfilledAt,omitempty"`
	RefundedAt       *time.Time     `json:"refundedAt,omitempty"`
}

// OrderPaidConfirmResult 描述统一支付确认入口落库后返回的正式单信息与异步队列所需上下文。
type OrderPaidConfirmResult struct {
	Order         ClientOrderView
	AlreadyPaid   bool
	SourceID      int
	DeviceCode    string
	DeviceOS      int
	PaidEventSent bool
}
