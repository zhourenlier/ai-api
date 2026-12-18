// Package handlers 按单一业务单文件封装 Worker 消费引擎分发的全部异步事件处理器。
package handlers

import (
	"errors"
	"fmt"

	"project.com/services/worker/consumer"
)

var (
	// ErrProductTargetNotFound 表示产品消息指向的整数 productId 不存在。
	ErrProductTargetNotFound = errors.New("product target not found")
	// ErrProductTargetDisabled 表示目标产品已停用，消费端不再处理其业务消息。
	ErrProductTargetDisabled = errors.New("product target disabled")
	// ErrProductTargetNotReady 表示目标产品尚未就绪，可延后重试。
	ErrProductTargetNotReady = errors.New("product target not ready")
	// ErrProductTargetDBUnavailable 表示目标产品库暂不可达，可延后重试。
	ErrProductTargetDBUnavailable = errors.New("product target db unavailable")
)

// mapProductTargetError 将产品子库访问错误统一映射为永久死信错误或可重试错误。
func mapProductTargetError(err error) error {
	switch {
	case errors.Is(err, ErrProductTargetNotFound):
		return consumer.Permanent(fmt.Errorf("MSG_PRODUCT_NOT_FOUND: %w", err))
	case errors.Is(err, ErrProductTargetDisabled):
		return consumer.Permanent(fmt.Errorf("MSG_PRODUCT_DISABLED: %w", err))
	case errors.Is(err, ErrProductTargetNotReady):
		return fmt.Errorf("MSG_PRODUCT_NOT_READY: %w", err)
	case errors.Is(err, ErrProductTargetDBUnavailable):
		return fmt.Errorf("MSG_PRODUCT_DB_UNAVAILABLE: %w", err)
	default:
		return err
	}
}
