package model

import (
	"time"

	sharedmodel "project.com/model"
)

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
	ChannelTradeNo   string         `json:"channelTradeNo,omitempty"`
	PayStatus        int            `json:"payStatus"`
	FulfillStatus    int            `json:"fulfillStatus"`
	PayToken         string         `json:"payToken,omitempty"`
	CheckoutURL      string         `json:"checkoutUrl,omitempty"`
	Params           map[string]any `json:"params"`
	ExpireAt         *time.Time     `json:"expireAt,omitempty"`
	CreatedAt        time.Time      `json:"createdAt"`
	PaidAt           *time.Time     `json:"paidAt,omitempty"`
	FulfilledAt      *time.Time     `json:"fulfilledAt,omitempty"`
	RefundedAt       *time.Time     `json:"refundedAt,omitempty"`
}

// OrderPaidConfirmResult 描述统一支付确认入口落库后返回的正式单信息与异步队列所需上下文。
type OrderPaidConfirmResult struct {
	Order                 ClientOrderView
	AlreadyPaid           bool
	DuplicateOrderCreated bool
	SourceOrderNo         string
	SourceID              int
	DeviceCode            string
	DeviceOS              int
	PaidEventSent         bool
}

// OrderCheckoutSummary 描述面向公共收银台页面返回的脱敏订单摘要（不含用户隐私字段）。
type OrderCheckoutSummary struct {
	OrderNo           string     `json:"orderNo"`
	IsTemp            bool       `json:"isTemp"`
	PlanName          string     `json:"planName"`
	Currency          string     `json:"currency"`
	OrderAmountCents  int64      `json:"orderAmountCents"`
	DiscountCents     int64      `json:"discountCents"`
	PayableCents      int64      `json:"payableCents"`
	PaidCents         int64      `json:"paidCents"`
	PayChannel        int        `json:"payChannel"`
	PayStatus         int        `json:"payStatus"`
	ChannelTradeNo    string     `json:"channelTradeNo,omitempty"`
	CanFreePay        bool       `json:"canFreePay"`
	AvailableChannels []string   `json:"availableChannels"`
	WechatMpAppID     string     `json:"wechatMpAppId,omitempty"`
	WechatOAuthURL    string     `json:"wechatOauthUrl,omitempty"`
	ReturnURL         string     `json:"returnUrl,omitempty"`
	ExpireAt          *time.Time `json:"expireAt,omitempty"`
	PaidAt            *time.Time `json:"paidAt,omitempty"`
	CreatedAt         time.Time  `json:"createdAt"`
}

// OrderPayInitiateInput 描述统一支付拉起入口的业务入参（支持登录态或免登 payToken，预留微信 oauthCode）。
type OrderPayInitiateInput struct {
	UserID    int
	OrderNo   string
	PayToken  string
	Channel   int
	TradeType string
	OAuthCode string
	ReturnURL string
	ClientIP  string
	RequestID string
}

// OrderPayInitiateResult 描述统一支付拉起入口的标准化返回结果（兼容免付/PC网页/H5/扫码/App/JSAPI）。
type OrderPayInitiateResult struct {
	Paid         bool             `json:"paid"`
	Order        *ClientOrderView `json:"order,omitempty"`
	Channel      int              `json:"channel"`
	TradeType    string           `json:"tradeType"`
	PayURL       string           `json:"payUrl,omitempty"`
	QRCode       string           `json:"qrCode,omitempty"`
	OrderStr     string           `json:"orderStr,omitempty"`
	JSAPIParams  map[string]any   `json:"jsapiParams,omitempty"`
	ClientParams map[string]any   `json:"clientParams,omitempty"`
	ExpireAt     *time.Time       `json:"expireAt,omitempty"`
}

// OrderPaySyncInput 描述公共收银台回跳或扫码轮询主动查单同步的业务入参。
type OrderPaySyncInput struct {
	UserID    int
	OrderNo   string
	PayToken  string
	RequestID string
}

// OrderPayContext 描述仓储层加载的单笔订单支付上下文（兼容临时单与已支付正式单）。
type OrderPayContext struct {
	View           ClientOrderView
	UserID         int
	PayAccountID   int
	LastPayChannel int
	LastTradeType  string
	PaySeq         int
	AlipayMchCode  string
	WechatMchCode  string
	SourceID       int
	DeviceCode     string
	DeviceOS       int
}

// PaymentAccountRecord 描述主库 payment_accounts 表映射至 api 业务层的账号元数据与密文配置。
type PaymentAccountRecord struct {
	ID        int
	Provider  int
	Code      string
	Name      string
	MchID     string
	AppID     string
	SignMode  int
	IsSandbox bool
	Status    int
	Config    sharedmodel.PaymentAccountConfig
	UpdatedAt time.Time
}

// UpdatePayAttemptInput 描述持久化更新临时单最近一次支付拉起上下文与序号的入参。
type UpdatePayAttemptInput struct {
	ProductID    int
	OrderNo      string
	PayAccountID int
	PayChannel   int
	TradeType    string
	PaySeq       int
}

// SettleOrderInput 描述业务层向仓储层发起统一临时单转正入账的纯领域参数。
type SettleOrderInput struct {
	OrderNo           string
	PayChannel        int
	PayAccountID      int
	PayMchID          string
	ChannelTradeNo    string
	ChannelOutTradeNo string
	PaidCents         int64
	PaidAt            time.Time
	PayNotifyRaw      map[string]any
}
