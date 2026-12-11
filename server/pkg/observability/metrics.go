package observability

import "sync/atomic"

type Counter string

const (
	MessagesPublished        Counter = "messages_published_total"
	MessagePublishFailures   Counter = "message_publish_failures_total"
	MessagesRetried          Counter = "messages_retried_total"
	MessageRetryFailures     Counter = "message_retry_failures_total"
	MessagesProcessed        Counter = "messages_processed_total"
	MessageProcessingFailure Counter = "message_processing_failures_total"
	MessagesDuplicate        Counter = "messages_duplicate_total"
	MessagesDeadLettered     Counter = "messages_dead_lettered_total"
)

type Metrics struct {
	values map[Counter]*atomic.Uint64
}

// NewMetrics 创建固定名称的并发安全进程计数器。
func NewMetrics() *Metrics {
	values := make(map[Counter]*atomic.Uint64)
	for _, name := range []Counter{MessagesPublished, MessagePublishFailures, MessagesRetried, MessageRetryFailures, MessagesProcessed, MessageProcessingFailure, MessagesDuplicate, MessagesDeadLettered} {
		values[name] = &atomic.Uint64{}
	}
	return &Metrics{values: values}
}

// Increment 增加一个已注册指标，未知名称会被忽略。
func (m *Metrics) Increment(name Counter) {
	if m == nil {
		return
	}
	if value, ok := m.values[name]; ok {
		value.Add(1)
	}
}

// Snapshot 返回当前固定指标快照供日志或导出器读取。
func (m *Metrics) Snapshot() map[string]uint64 {
	result := make(map[string]uint64, len(m.values))
	if m == nil {
		return result
	}
	for name, value := range m.values {
		result[string(name)] = value.Load()
	}
	return result
}
