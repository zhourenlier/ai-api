package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"project.com/pkg/messaging"
	"project.com/services/worker/consumer"
)

// PointOperationExecResult 描述单笔积分队列操作消费落账后的结果。
type PointOperationExecResult struct {
	Duplicate   bool
	AlreadyDone bool
	Status      int
}

// ProductPointOperationStore 定义在目标产品子库事务内幂等执行积分操作单落账的窄接口。
type ProductPointOperationStore interface {
	ExecutePointOperationIdempotent(ctx context.Context, productID int, consumerName, messageID string, payload messaging.PointsOperationPayload) (PointOperationExecResult, error)
}

// PointOperationHandler 消费 points.operation.requested，统一在独立 points 队列中完成扣减、原路回退与活动/常规发放落账。
type PointOperationHandler struct {
	store  ProductPointOperationStore
	logger *slog.Logger
}

// NewPointOperationHandler 创建会员积分异步操作事件处理器。
func NewPointOperationHandler(store ProductPointOperationStore, logger *slog.Logger) *PointOperationHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &PointOperationHandler{store: store, logger: logger}
}

// EventType 返回该处理器绑定的会员积分异步操作事件类型。
func (h *PointOperationHandler) EventType() string {
	return messaging.EventPointsOperationRequested
}

// Handle 校验积分操作载荷并在目标产品子库单事务内完成幂等落账与年度分表流水写入。
func (h *PointOperationHandler) Handle(ctx context.Context, event messaging.Event) error {
	if event.ProductID <= 0 {
		return consumer.Permanent(fmt.Errorf("INVALID_EVENT: missing productId"))
	}
	var payload messaging.PointsOperationPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil || payload.OpID <= 0 {
		return consumer.Permanent(fmt.Errorf("INVALID_EVENT: invalid points operation payload"))
	}
	res, err := h.store.ExecutePointOperationIdempotent(ctx, event.ProductID, consumer.ConsumerName, event.ID, payload)
	if err != nil {
		return mapProductTargetError(err)
	}
	h.logger.Info("points.operation.handled",
		"product_id", event.ProductID,
		"op_id", payload.OpID,
		"op_no", payload.OpNo,
		"user_id", payload.UserID,
		"op_type", payload.OpType,
		"status", res.Status,
		"duplicate", res.Duplicate || res.AlreadyDone,
		"message_id", event.ID,
	)
	return nil
}
