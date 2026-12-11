package consumer

import (
	"context"
	"errors"
	"fmt"

	"project.com/pkg/messaging"
)

var ErrUnknownEvent = errors.New("unknown event type")

type PermanentError struct{ Err error }

// Error 返回永久失败原因。
func (e *PermanentError) Error() string { return e.Err.Error() }

// Unwrap 保留原始永久失败原因。
func (e *PermanentError) Unwrap() error { return e.Err }

// Permanent 将不可重试错误标记为应直接进入 DLQ。
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return &PermanentError{Err: err}
}

// IsPermanent 判断处理错误是否不应重试。
func IsPermanent(err error) bool {
	var permanent *PermanentError
	return errors.As(err, &permanent)
}

type Handler interface {
	EventType() string
	Handle(context.Context, messaging.Event) error
}

type Registry struct{ handlers map[string]Handler }

// NewRegistry 创建精确事件类型注册表，重复或空类型会拒绝启动。
func NewRegistry(handlers ...Handler) (*Registry, error) {
	registry := &Registry{handlers: make(map[string]Handler, len(handlers))}
	for _, handler := range handlers {
		if handler == nil || handler.EventType() == "" {
			return nil, fmt.Errorf("worker handler event type is required")
		}
		if _, exists := registry.handlers[handler.EventType()]; exists {
			return nil, fmt.Errorf("duplicate worker handler for %s", handler.EventType())
		}
		registry.handlers[handler.EventType()] = handler
	}
	return registry, nil
}

// Handle 精确分发事件；未知事件被标记为永久失败。
func (registry *Registry) Handle(ctx context.Context, event messaging.Event) error {
	handler, exists := registry.handlers[event.Type]
	if !exists {
		return Permanent(fmt.Errorf("%w: %s", ErrUnknownEvent, event.Type))
	}
	return handler.Handle(ctx, event)
}
