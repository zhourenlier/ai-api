package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"project.com/pkg/messaging"
	"project.com/services/worker/consumer"
)

// OrderCallbackExecResult 描述单次外部回调执行结果及是否需要经延迟交换机调度下一次重试。
type OrderCallbackExecResult struct {
	Succeeded   bool
	ShouldRetry bool
	RetryDelay  time.Duration
	ProductKey  string
	QueueMode   string
	HTTPCode    int
	FailCount   int
}

// ProductOrderCallbackExecutor 定义读取回调任务、发起带签名的 5 秒超时 HTTP POST、校验成功并更新状态或合并 params 的窄接口。
type ProductOrderCallbackExecutor interface {
	ExecuteCallback(ctx context.Context, productID, callbackID int) (OrderCallbackExecResult, error)
}

// DelayedCallbackDispatcher 定义经 RabbitMQ 延迟交换机投递阶梯重试回调事件的窄接口。
type DelayedCallbackDispatcher interface {
	PublishDelayed(ctx context.Context, event messaging.Event, queueMode, productKey string, delay time.Duration) error
}

// OrderCallbackHandler 消费 product.order.callback_requested，执行外部 HTTP 回调并在失败时经延迟交换机阶梯重试。
type OrderCallbackHandler struct {
	executor   ProductOrderCallbackExecutor
	dispatcher DelayedCallbackDispatcher
	logger     *slog.Logger
}

// NewOrderCallbackHandler 创建订单支付/退款外部回调通知处理器。
func NewOrderCallbackHandler(executor ProductOrderCallbackExecutor, dispatcher DelayedCallbackDispatcher, logger *slog.Logger) *OrderCallbackHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &OrderCallbackHandler{executor: executor, dispatcher: dispatcher, logger: logger}
}

// EventType 返回该处理器绑定的订单外部回调事件类型。
func (h *OrderCallbackHandler) EventType() string {
	return messaging.EventProductOrderCallbackRequested
}

// Handle 执行目标订单外部回调任务；若对方响应失败且未达重试上限，则按阶梯延迟重新投递。
func (h *OrderCallbackHandler) Handle(ctx context.Context, event messaging.Event) error {
	if event.ProductID <= 0 {
		return consumer.Permanent(fmt.Errorf("INVALID_EVENT: missing productId"))
	}
	var payload messaging.ProductOrderCallbackPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil || payload.CallbackID <= 0 {
		return consumer.Permanent(fmt.Errorf("INVALID_EVENT: invalid order callback payload"))
	}
	res, err := h.executor.ExecuteCallback(ctx, event.ProductID, payload.CallbackID)
	if err != nil {
		return mapProductTargetError(err)
	}
	if res.ShouldRetry && h.dispatcher != nil && res.ProductKey != "" {
		nextEvt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderCallbackRequested, event.ProductID, event.CorrelationID, payload)
		if evtErr == nil {
			if pubErr := h.dispatcher.PublishDelayed(ctx, nextEvt, res.QueueMode, res.ProductKey, res.RetryDelay); pubErr != nil {
				h.logger.Warn("schedule delayed order callback retry failed",
					"product_id", event.ProductID, "callback_id", payload.CallbackID, "fail_count", res.FailCount, "error", pubErr)
			}
		}
	}
	h.logger.Info("product.order.callback.handled",
		"product_id", event.ProductID,
		"callback_id", payload.CallbackID,
		"order_no", payload.OrderNo,
		"succeeded", res.Succeeded,
		"http_code", res.HTTPCode,
		"fail_count", res.FailCount,
		"should_retry", res.ShouldRetry,
	)
	return nil
}
