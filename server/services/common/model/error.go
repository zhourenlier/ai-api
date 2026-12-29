// Package model 定义公共网关服务专属的 DTO、支付页视图参数、回调领域模型与哨兵错误。
package model

import (
	"errors"
	"time"

	sharedmodel "project.com/model"
)

var (
	// ErrUnsupportedProvider 表示当前回调通道尚未接入或不受支持。
	ErrUnsupportedProvider = errors.New("unsupported webhook provider")
	// ErrInvalidWebhookSignature 表示第三方回调验签或报文解密失败。
	ErrInvalidWebhookSignature = errors.New("invalid webhook signature")
	// ErrPaymentAccountNotFound 表示回调对应的收单支付账号不存在或已停用。
	ErrPaymentAccountNotFound = errors.New("payment account not found")
	// ErrTempOrderNotFound 表示临时订单与正式订单均不存在（可能已过 3 天清理）。
	ErrTempOrderNotFound = errors.New("temp order not found")
	// ErrOrderRefundNotFound 表示异步退款通知对应的退款单记录不存在。
	ErrOrderRefundNotFound = errors.New("order refund not found")
)

// CheckoutPageView 描述公共支付页轻量模板渲染所需的最小上下文（不包含任何敏感业务数据）。
type CheckoutPageView struct {
	APIBaseURL string
	ProductKey string
	OrderNo    string
	PayToken   string
	Returning  bool
}

// WebhookNotifyRequest 描述第三方支付或退款异步通知的标准化入参。
type WebhookNotifyRequest struct {
	Provider    string
	AccountCode string
	ProductID   int
	IsRefund    bool
	Headers     map[string]string
	Body        []byte
	RawQuery    string
	ClientIP    string
}

// WebhookNotifyResult 描述第三方异步通知处理完成后的原始协议响应（如支付宝纯文本 success / failure）。
type WebhookNotifyResult struct {
	HTTPStatus  int
	ContentType string
	Body        string
}

// AccountRecord 描述主库全局支付账号在 common 服务业务层的纯领域视图。
type AccountRecord struct {
	ID        int
	Provider  int
	Code      string
	MchID     string
	AppID     string
	SignMode  int
	IsSandbox bool
	Status    int
	Config    sharedmodel.PaymentAccountConfig
	UpdatedAt time.Time
}

// ProductRoute 描述投递 RabbitMQ 产品事件所需的目标产品路由元信息。
type ProductRoute struct {
	ID        int
	Key       string
	QueueMode string
}

// SettleInput 描述 common 回调服务触发产品子库统一转正事务的入参。
type SettleInput struct {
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

// SettleResult 描述 common 回调服务转正落库后的结果（显式区分首次入账、同流水幂等与重复付款复制建单）。
type SettleResult struct {
	OrderID               int
	OrderNo               string
	UserID                int
	PlanID                int
	PlanType              int
	PaidCents             int64
	SourceID              int
	DeviceCode            string
	DeviceOS              int
	AlreadyPaid           bool
	DuplicateOrderCreated bool
	SourceOrderNo         string
}

// RefundAbortInput 描述第三方异步退款通知确认永久失败后回滚订单状态的标准入参。
type RefundAbortInput struct {
	RefundNo   string
	OrderNo    string
	FailReason string
	Now        time.Time
}

// RefundConfirmInput 描述 common 回调服务落盘第三方异步退款通知结果的标准入参。
type RefundConfirmInput struct {
	RefundNo        string
	OrderNo         string
	ChannelRefundNo string
	RawPayload      map[string]any
	Now             time.Time
}

// RefundConfirmResult 描述第三方异步退款通知在产品子库确认后的核心字段，用于投递退款完成事件。
type RefundConfirmResult struct {
	RefundNo        string
	OrderID         int
	OrderNo         string
	UserID          int
	UserCouponID    int
	RefundCents     int64
	OperatorAdminID int
	Reason          string
	AlreadyFinished bool
}
