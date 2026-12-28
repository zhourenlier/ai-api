package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"project.com/pkg/messaging"
	"project.com/services/worker/consumer"
)

// OrderRefundedRevokeResult 描述退款异步回收（会员权益回收+原路退券+退款回调建单）事务完成结果。
type OrderRefundedRevokeResult struct {
	Duplicate  bool
	CallbackID int
	ProductKey string
	QueueMode  string
}

// ProductOrderRefundedStore 定义在目标产品子库同一事务内完成退款权益回收与原路退券的窄接口。
type ProductOrderRefundedStore interface {
	RevokeRefundedOrderIdempotent(ctx context.Context, productID int, consumerName, messageID string, payload messaging.ProductOrderRefundedPayload) (OrderRefundedRevokeResult, error)
}

// OrderRefundedHandler 消费 product.order.refunded，幂等回收会员版本授权、原路退回优惠券并触发子系统退款回调。
type OrderRefundedHandler struct {
	store      ProductOrderRefundedStore
	dispatcher OrderCallbackDispatcher
	logger     *slog.Logger
}

// NewOrderRefundedHandler 创建产品订单退款异步回收与退券处理器。
func NewOrderRefundedHandler(store ProductOrderRefundedStore, dispatcher OrderCallbackDispatcher, logger *slog.Logger) *OrderRefundedHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &OrderRefundedHandler{store: store, dispatcher: dispatcher, logger: logger}
}

// EventType 返回该处理器绑定的产品订单退款成功事件类型。
func (h *OrderRefundedHandler) EventType() string {
	return messaging.EventProductOrderRefunded
}

// Handle 校验退款载荷、在产品子库事务内完成幂等权益回收与原路退券，并按配置投递退款外部回调事件。
func (h *OrderRefundedHandler) Handle(ctx context.Context, event messaging.Event) error {
	if event.ProductID <= 0 {
		return consumer.Permanent(fmt.Errorf("INVALID_EVENT: missing productId"))
	}
	var payload messaging.ProductOrderRefundedPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil || payload.OrderNo == "" || payload.RefundNo == "" {
		return consumer.Permanent(fmt.Errorf("INVALID_EVENT: invalid order refunded payload"))
	}
	res, err := h.store.RevokeRefundedOrderIdempotent(ctx, event.ProductID, consumer.ConsumerName, event.ID, payload)
	if err != nil {
		return mapProductTargetError(err)
	}
	if !res.Duplicate && res.CallbackID > 0 && h.dispatcher != nil && res.ProductKey != "" {
		cbEvt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderCallbackRequested, event.ProductID, event.CorrelationID, messaging.ProductOrderCallbackPayload{
			CallbackID: res.CallbackID,
			OrderNo:    payload.OrderNo,
			EventType:  2,
		})
		if evtErr == nil {
			if pubErr := h.dispatcher.Publish(ctx, cbEvt, res.QueueMode, res.ProductKey); pubErr != nil {
				h.logger.Warn("dispatch refunded order callback event failed",
					"product_id", event.ProductID, "order_no", payload.OrderNo, "callback_id", res.CallbackID, "error", pubErr)
			}
		}
	}
	h.logger.Info("product.order.refunded.handled",
		"product_id", event.ProductID,
		"order_no", payload.OrderNo,
		"refund_no", payload.RefundNo,
		"callback_id", res.CallbackID,
		"message_id", event.ID,
		"duplicate", res.Duplicate,
	)
	return nil
}
