package model

import (
	"time"

	sharedmodel "project.com/model"
)

// AdminOrder 表示管理端查看的正式订单核心领域对象。
type AdminOrder struct {
	ID                 int
	OrderNo            string
	BizOrderNo         string
	SourceClient       string
	UserID             int
	PlanID             int
	PlanType           int
	PlanName           string
	PlanSnapshot       sharedmodel.OrderPlanSnapshot
	Currency           string
	IsCustomPrice      bool
	PlanPriceCents     int64
	OrderAmountCents   int64
	DiscountCents      int64
	PaidCents          int64
	RefundedCents      int64
	UserCouponID       int
	CouponID           int
	PayChannel         int
	PayAccountID       int
	PayMchID           string
	ChannelTradeNo     string
	ChannelOutTradeNo  string
	DuplicateOfOrderNo string
	DerivedOrderNos    []string
	PayStatus          int
	FulfillStatus      int
	NotifyURL          string
	Params             map[string]any
	OrderCreatedAt     time.Time
	PaidAt             time.Time
	FulfilledAt        *time.Time
	RefundedAt         *time.Time
	Extra              *AdminOrderExtra
}

// AdminOrderExtra 表示正式订单 1:1 关联的归因环境与三方支付原始报文冷数据。
type AdminOrderExtra struct {
	SourceID     int
	DeviceCode   string
	DeviceOS     int
	ClientIP     string
	UserAgent    string
	PayNotifyRaw map[string]any
}

// AdminTempOrder 表示管理端查看的未支付临时订单领域对象。
type AdminTempOrder struct {
	ID               int
	OrderNo          string
	BizOrderNo       string
	SourceClient     string
	UserID           int
	PlanID           int
	PlanType         int
	PlanName         string
	Currency         string
	IsCustomPrice    bool
	PlanPriceCents   int64
	OrderAmountCents int64
	DiscountCents    int64
	PayableCents     int64
	UserCouponID     int
	SourceID         int
	ExpireAt         time.Time
	CreatedAt        time.Time
}

// AdminOrderRefund 表示管理端查看的单条订单退款记录。
type AdminOrderRefund struct {
	ID              int
	RefundNo        string
	OrderID         int
	OrderNo         string
	UserID          int
	PayChannel      int
	RefundCents     int64
	UserCouponID    int
	Status          int
	ChannelRefundNo string
	Reason          string
	OperatorAdminID int
	RefundedAt      *time.Time
	CreatedAt       time.Time
}

// AdminOrderCallback 表示管理端查看的单条订单支付/退款外部回调通知任务。
type AdminOrderCallback struct {
	ID           int
	OrderID      int
	OrderNo      string
	RefundNo     string
	EventType    int
	NotifyURL    string
	Payload      map[string]any
	ResponseData map[string]any
	Status       int
	FailCount    int
	MaxRetries   int
	NextRetryAt  *time.Time
	LastHTTPCode int
	LastError    string
	SucceededAt  *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// AdminOrderListFilter 描述后台分页检索正式订单的筛选条件。
type AdminOrderListFilter struct {
	UserID            *int
	OrderNo           string
	BizOrderNo        string
	ChannelOutTradeNo string
	PayMchID          string
	OnlyDuplicate     bool
	PlanID            *int
	PayStatus         *int
	FulfillStatus     *int
	PayChannel        *int
}

// AdminTempOrderListFilter 描述后台分页检索未支付临时订单的筛选条件。
type AdminTempOrderListFilter struct {
	UserID  *int
	OrderNo string
	PlanID  *int
}

// AdminOrderRefundListFilter 描述后台分页检索退款记录的筛选条件。
type AdminOrderRefundListFilter struct {
	UserID   *int
	OrderNo  string
	RefundNo string
	Status   *int
}

// AdminOrderCallbackListFilter 描述后台分页监控回调通知任务的筛选条件。
type AdminOrderCallbackListFilter struct {
	OrderNo   string
	EventType *int
	Status    *int
}

// AdminOrderRefundInput 描述管理端对指定已支付订单发起整单退款所需的聚合入参。
type AdminOrderRefundInput struct {
	ProductID       int
	ProductKey      string
	QueueMode       string
	OrderID         int
	OperatorAdminID int
	Reason          string
	RequestID       string
}
