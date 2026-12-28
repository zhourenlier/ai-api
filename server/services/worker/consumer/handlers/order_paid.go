package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"project.com/pkg/messaging"
	"project.com/services/worker/consumer"
)

// OrderPaidFulfillResult 描述订单支付履约事务完成后返回的结果（含是否触发外部回调任务）。
type OrderPaidFulfillResult struct {
	Duplicate  bool
	CallbackID int
	ProductKey string
	QueueMode  string
}

// ProductOrderPaidStore 定义在目标产品子库同一事务内完成订单履约（会员授权+渠道购买统计+回调建单）的窄接口。
type ProductOrderPaidStore interface {
	FulfillPaidOrderIdempotent(ctx context.Context, productID int, consumerName, messageID string, payload messaging.ProductOrderPaidPayload) (OrderPaidFulfillResult, error)
}

// OrderCallbackDispatcher 定义在生成外部回调通知任务后投递异步回调事件的窄接口。
type OrderCallbackDispatcher interface {
	Publish(ctx context.Context, event messaging.Event, queueMode, productKey string) error
}

// OrderPaidHandler 消费 product.order.paid，幂等发放会员版本权益、记渠道购买统计并触发子系统支付回调任务。
type OrderPaidHandler struct {
	store      ProductOrderPaidStore
	dispatcher OrderCallbackDispatcher
	logger     *slog.Logger
}

// NewOrderPaidHandler 创建产品订单支付成功异步履约处理器。
func NewOrderPaidHandler(store ProductOrderPaidStore, dispatcher OrderCallbackDispatcher, logger *slog.Logger) *OrderPaidHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &OrderPaidHandler{store: store, dispatcher: dispatcher, logger: logger}
}

// EventType 返回该处理器绑定的产品订单支付成功事件类型。
func (h *OrderPaidHandler) EventType() string {
	return messaging.EventProductOrderPaid
}

// Handle 校验订单支付载荷、在对应产品子库事务内完成幂等履约，并在存在生效回调地址时投递异步回调事件。
func (h *OrderPaidHandler) Handle(ctx context.Context, event messaging.Event) error {
	if event.ProductID <= 0 {
		return consumer.Permanent(fmt.Errorf("INVALID_EVENT: missing productId"))
	}
	var payload messaging.ProductOrderPaidPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil || payload.OrderNo == "" {
		return consumer.Permanent(fmt.Errorf("INVALID_EVENT: invalid order paid payload"))
	}
	res, err := h.store.FulfillPaidOrderIdempotent(ctx, event.ProductID, consumer.ConsumerName, event.ID, payload)
	if err != nil {
		return mapProductTargetError(err)
	}
	if !res.Duplicate && res.CallbackID > 0 && h.dispatcher != nil && res.ProductKey != "" {
		cbEvt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderCallbackRequested, event.ProductID, event.CorrelationID, messaging.ProductOrderCallbackPayload{
			CallbackID: res.CallbackID,
			OrderNo:    payload.OrderNo,
			EventType:  1,
		})
		if evtErr == nil {
			if pubErr := h.dispatcher.Publish(ctx, cbEvt, res.QueueMode, res.ProductKey); pubErr != nil {
				h.logger.Warn("dispatch paid order callback event failed",
					"product_id", event.ProductID, "order_no", payload.OrderNo, "callback_id", res.CallbackID, "error", pubErr)
			}
		}
	}
	h.logger.Info("product.order.paid.handled",
		"product_id", event.ProductID,
		"order_no", payload.OrderNo,
		"user_id", payload.UserID,
		"callback_id", res.CallbackID,
		"message_id", event.ID,
		"duplicate", res.Duplicate,
	)
	return nil
}
