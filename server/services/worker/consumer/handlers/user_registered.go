package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"project.com/pkg/messaging"
	"project.com/services/worker/consumer"
)

// ProductUserEventStore 定义在目标产品子库同一事务内完成幂等校验与业务处理的窄接口。
type ProductUserEventStore interface {
	RecordUserRegisteredIdempotent(ctx context.Context, productID int, consumerName, messageID string, payload messaging.ProductUserRegisteredPayload) (duplicate bool, err error)
}

// UserRegisteredHandler 消费 product.user.registered，按整数 productId 连接对应产品子库并在同库事务写幂等记录。
type UserRegisteredHandler struct {
	store  ProductUserEventStore
	logger *slog.Logger
}

// NewUserRegisteredHandler 创建产品用户注册事件处理器。
func NewUserRegisteredHandler(store ProductUserEventStore, logger *slog.Logger) *UserRegisteredHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &UserRegisteredHandler{store: store, logger: logger}
}

// EventType 返回该处理器绑定的产品业务事件类型（不含 productKey）。
func (h *UserRegisteredHandler) EventType() string {
	return messaging.EventProductUserRegistered
}

// Handle 校验产品用户注册载荷并在对应产品子库事务内完成幂等落盘与结构化日志输出。
func (h *UserRegisteredHandler) Handle(ctx context.Context, event messaging.Event) error {
	if event.ProductID <= 0 {
		return consumer.Permanent(fmt.Errorf("INVALID_EVENT: missing productId"))
	}
	var payload messaging.ProductUserRegisteredPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil || payload.UserID <= 0 {
		return consumer.Permanent(fmt.Errorf("INVALID_EVENT: invalid user registered payload"))
	}
	duplicate, err := h.store.RecordUserRegisteredIdempotent(ctx, event.ProductID, consumer.ConsumerName, event.ID, payload)
	if err != nil {
		return mapProductTargetError(err)
	}
	h.logger.Info("product.user.registered.handled",
		"product_id", event.ProductID,
		"user_id", payload.UserID,
		"username", payload.Username,
		"message_id", event.ID,
		"duplicate", duplicate,
	)
	return nil
}
