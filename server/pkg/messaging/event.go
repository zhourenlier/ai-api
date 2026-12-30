// Package messaging 负责 RabbitMQ 拓扑声明、确认发布、失败兜底 Outbox 接入与按队列消费。
package messaging

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	sharedmodel "project.com/model"
)

const (
	// ProductSchemaVersion 标识产品子库公共表结构的当前版本号，复用共享 model 真相源。
	ProductSchemaVersion = sharedmodel.ProductSchemaVersion
	// EventProductProvisionRequested 表示请求为新建或失败产品执行建库与公共表结构迁移。
	EventProductProvisionRequested = "platform.product.provision_requested"
	// EventProductUserRegistered 表示某产品子库中完成了新用户注册。
	EventProductUserRegistered = "product.user.registered"
	// EventProductSourceEventReported 表示客户端或业务服务上报了单条推广渠道闭环事件。
	EventProductSourceEventReported = "product.source.event_reported"
	// EventSMSSendRequested 表示请求经独立 sms 队列异步下发单条短信验证码。
	EventSMSSendRequested = "sms.message.send_requested"
	// EventEmailSendRequested 表示请求经独立 email 队列异步下发单条邮件验证码。
	EventEmailSendRequested = "email.message.send_requested"
	// EventProductOrderPaid 表示某产品子库中的订单已完成支付确认并迁入正式表，需异步履约发放权益与推送外部回调。
	EventProductOrderPaid = "product.order.paid"
	// EventProductOrderRefunded 表示某产品子库中的正式订单已确认退款，需异步回收会员权益、原路退回优惠券与推送外部回调。
	EventProductOrderRefunded = "product.order.refunded"
	// EventProductOrderCallbackRequested 表示请求异步向业务子系统推送单条支付或退款 HTTP 回调通知（支持延迟重试）。
	EventProductOrderCallbackRequested = "product.order.callback_requested"
	// EventPointsOperationRequested 表示请求经独立 points 队列异步执行单笔会员积分扣减、原路回退或发放落账。
	EventPointsOperationRequested = "points.operation.requested"
)

const (
	// SourceEventVisit 表示落地页访问事件。
	SourceEventVisit = sharedmodel.SourceEventVisit
	// SourceEventDownload 表示安装包下载事件。
	SourceEventDownload = sharedmodel.SourceEventDownload
	// SourceEventPreinstall 表示安装包启动事件。
	SourceEventPreinstall = sharedmodel.SourceEventPreinstall
	// SourceEventInstall 表示安装成功事件。
	SourceEventInstall = sharedmodel.SourceEventInstall
	// SourceEventInstallFail 表示安装失败事件。
	SourceEventInstallFail = sharedmodel.SourceEventInstallFail
	// SourceEventOnline 表示客户端上线活跃事件。
	SourceEventOnline = sharedmodel.SourceEventOnline
	// SourceEventLogin 表示用户登录事件。
	SourceEventLogin = sharedmodel.SourceEventLogin
	// SourceEventOrder 表示创建订单事件。
	SourceEventOrder = sharedmodel.SourceEventOrder
	// SourceEventBuy 表示购买支付成功事件。
	SourceEventBuy = sharedmodel.SourceEventBuy
	// SourceEventUninstall 表示卸载事件。
	SourceEventUninstall = sharedmodel.SourceEventUninstall
)

// IsValidSourceEventType 校验整数事件类型是否属于受支持的 10 类推广闭环事件枚举。
func IsValidSourceEventType(eventType int) bool {
	return sharedmodel.IsValidSourceEventType(eventType)
}

// SourceEventTypeName 返回整数事件类型对应的语义代码，非法值返回空字符串。
func SourceEventTypeName(eventType int) string {
	return sharedmodel.SourceEventTypeName(eventType)
}

// ProductProvisionPayload 描述平台建库任务的事件载荷。
type ProductProvisionPayload struct {
	ProductID           int    `json:"productId"`
	ProductKey          string `json:"productKey"`
	DBName              string `json:"dbName"`
	TargetSchemaVersion string `json:"targetSchemaVersion"`
	Trigger             string `json:"trigger"`
	OperatorAdminID     int    `json:"operatorAdminId"`
}

// ProductUserRegisteredPayload 描述产品用户注册事件载荷。
type ProductUserRegisteredPayload struct {
	UserID   int    `json:"userId"`
	Username string `json:"username"`
}

// ProductSourceEventPayload 描述推广渠道闭环事件上报消息载荷。
type ProductSourceEventPayload struct {
	Source     string `json:"source"`
	EventType  int    `json:"eventType"`
	DeviceCode string `json:"deviceCode"`
	Os         int    `json:"os,omitempty"`
}

// SMSSendPayload 描述投递至独立 sms 队列的短信验证码下发载荷。
type SMSSendPayload struct {
	ProductKey    string `json:"productKey,omitempty"`
	Phone         string `json:"phone"`
	Scene         string `json:"scene"`
	Code          string `json:"code"`
	ExpireSeconds int    `json:"expireSeconds"`
}

// EmailSendPayload 描述投递至独立 email 队列的邮件验证码下发载荷。
type EmailSendPayload struct {
	ProductKey    string `json:"productKey,omitempty"`
	Email         string `json:"email"`
	Scene         string `json:"scene"`
	Code          string `json:"code"`
	ExpireSeconds int    `json:"expireSeconds"`
}

// ProductOrderPaidPayload 描述订单支付确认后投递至产品队列的异步履约事件载荷。
type ProductOrderPaidPayload struct {
	OrderID    int    `json:"orderId"`
	OrderNo    string `json:"orderNo"`
	UserID     int    `json:"userId"`
	PlanID     int    `json:"planId"`
	PlanType   int    `json:"planType"`
	SourceID   int    `json:"sourceId"`
	PaidCents  int64  `json:"paidCents"`
	DeviceCode string `json:"deviceCode,omitempty"`
	DeviceOS   int    `json:"deviceOs,omitempty"`
}

// ProductOrderRefundedPayload 描述正式订单确认退款后投递至产品队列的异步回收与原路退券事件载荷。
type ProductOrderRefundedPayload struct {
	RefundNo        string `json:"refundNo"`
	OrderID         int    `json:"orderId"`
	OrderNo         string `json:"orderNo"`
	UserID          int    `json:"userId"`
	UserCouponID    int    `json:"userCouponId"`
	RefundCents     int64  `json:"refundCents"`
	OperatorAdminID int    `json:"operatorAdminId"`
	Reason          string `json:"reason,omitempty"`
}

// ProductOrderCallbackPayload 描述单条订单支付/退款外部 HTTP 回调通知投递载荷。
type ProductOrderCallbackPayload struct {
	CallbackID int    `json:"callbackId"`
	OrderNo    string `json:"orderNo"`
	EventType  int    `json:"eventType"`
}

// PointsOperationPayload 描述投递至独立 points 队列的单笔积分异步操作（扣减/回退/发放）载荷。
type PointsOperationPayload struct {
	OpID           int    `json:"opId"`
	OpNo           string `json:"opNo"`
	UserID         int    `json:"userId"`
	OpType         int    `json:"opType"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// Event 是通过 RabbitMQ 交换的统一稳定事件信封。
type Event struct {
	ID            string          `json:"id"`
	Type          string          `json:"type"`
	Version       int             `json:"version"`
	OccurredAt    time.Time       `json:"occurredAt"`
	CorrelationID string          `json:"correlationId"`
	ProductID     int             `json:"productId,omitempty"`
	Payload       json.RawMessage `json:"payload"`
}

// Validate 校验事件信封完整性；product.* 事件必须携带正整数 productId，platform.* 不得携带 productId，sms.* 允许可选非负 productId。
func (event Event) Validate() error {
	if event.ID == "" || event.Type == "" || event.Version <= 0 || event.OccurredAt.IsZero() {
		return fmt.Errorf("event id, type, positive version, and occurredAt are required")
	}
	if (strings.HasPrefix(event.Type, "product.") || strings.HasPrefix(event.Type, "points.")) && event.ProductID <= 0 {
		return fmt.Errorf("product/points event %q requires positive productId", event.Type)
	}
	if strings.HasPrefix(event.Type, "platform.") && event.ProductID != 0 {
		return fmt.Errorf("platform event %q must not carry productId", event.Type)
	}
	if (strings.HasPrefix(event.Type, "sms.") || strings.HasPrefix(event.Type, "email.")) && event.ProductID < 0 {
		return fmt.Errorf("notification event %q must not carry negative productId", event.Type)
	}
	return nil
}

// NewProductEvent 构造携带随机消息 ID、正整数 productId 与 JSON 载荷的标准产品业务事件信封。
func NewProductEvent(eventType string, productID int, correlationID string, payload any) (Event, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Event{}, err
	}
	var idBytes [16]byte
	_, _ = rand.Read(idBytes[:])
	evt := Event{
		ID:            hex.EncodeToString(idBytes[:]),
		Type:          eventType,
		Version:       1,
		OccurredAt:    time.Now().UTC(),
		CorrelationID: correlationID,
		ProductID:     productID,
		Payload:       raw,
	}
	if err := evt.Validate(); err != nil {
		return Event{}, err
	}
	return evt, nil
}
