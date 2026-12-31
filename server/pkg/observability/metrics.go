// Package observability 提供进程内并发安全的运行指标计数器与快照导出能力。
package observability

import "sync/atomic"

// Counter 表示已注册的指标名称常量。
type Counter string

const (
	MessagesPublished         Counter = "messages_published_total"
	MessagePublishFailures    Counter = "message_publish_failures_total"
	MessagesRetried           Counter = "messages_retried_total"
	MessageRetryFailures      Counter = "message_retry_failures_total"
	MessagesProcessed         Counter = "messages_processed_total"
	MessageProcessingFailure  Counter = "message_processing_failures_total"
	MessagesDuplicate         Counter = "messages_duplicate_total"
	MessagesDeadLettered      Counter = "messages_dead_lettered_total"
	OutboxWritten             Counter = "outbox_written_total"
	OutboxWriteFailures       Counter = "outbox_write_failures_total"
	OutboxRelayed             Counter = "outbox_relayed_total"
	OutboxRelayFailures       Counter = "outbox_relay_failures_total"
	OutboxDead                Counter = "outbox_dead_total"
	OutboxPurged              Counter = "outbox_purged_total"
	ProductDBPoolEvictions    Counter = "product_db_pool_evictions_total"
	ProductDBLocationMismatch Counter = "product_db_location_mismatch_total"
	ClientTokenInvalid        Counter = "client_token_invalid_total"
	SMSSendRequested          Counter = "sms_send_requested_total"
	SMSDispatched             Counter = "sms_dispatched_total"
	SMSDispatchedFailures     Counter = "sms_dispatched_failures_total"
	SMSSendLogWriteFailures   Counter = "sms_send_log_write_failures_total"
	SMSSendLogsPurged         Counter = "sms_send_logs_purged_total"
	SMSCodeVerified           Counter = "sms_code_verified_total"
	SMSCodeVerifyFailures     Counter = "sms_code_verify_failures_total"
	EmailSendRequested        Counter = "email_send_requested_total"
	EmailDispatched           Counter = "email_dispatched_total"
	EmailCodeVerified         Counter = "email_code_verified_total"
	EmailCodeVerifyFailures   Counter = "email_code_verify_failures_total"
	CaptchaGenerated          Counter = "captcha_generated_total"
	CaptchaVerified           Counter = "captcha_verified_total"
	CaptchaVerifyFailures     Counter = "captcha_verify_failures_total"
	PointOpsEnqueued          Counter = "point_ops_enqueued_total"
	PointOpsSucceeded         Counter = "point_ops_succeeded_total"
	PointOpsFailed            Counter = "point_ops_failed_total"
	PointFreezeTimeouts       Counter = "point_freeze_timeouts_total"
	PointHistoryPurged        Counter = "point_history_purged_total"
	RateLimitAllowed          Counter = "rate_limit_allowed_total"
	RateLimitBlocked          Counter = "rate_limit_blocked_total"
	RateLimitDryRunWouldBlock Counter = "rate_limit_dry_run_would_block_total"
	RateLimitRedisFallback    Counter = "rate_limit_redis_fallback_total"
)

// Metrics 维护固定集合的无锁原子计数器。
type Metrics struct {
	values map[Counter]*atomic.Uint64
}

// NewMetrics 创建固定名称的并发安全进程计数器。
func NewMetrics() *Metrics {
	values := make(map[Counter]*atomic.Uint64)
	for _, name := range []Counter{
		MessagesPublished, MessagePublishFailures, MessagesRetried, MessageRetryFailures,
		MessagesProcessed, MessageProcessingFailure, MessagesDuplicate, MessagesDeadLettered,
		OutboxWritten, OutboxWriteFailures, OutboxRelayed, OutboxRelayFailures,
		OutboxDead, OutboxPurged, ProductDBPoolEvictions, ProductDBLocationMismatch, ClientTokenInvalid,
		SMSSendRequested, SMSDispatched, SMSDispatchedFailures, SMSSendLogWriteFailures, SMSSendLogsPurged, SMSCodeVerified, SMSCodeVerifyFailures,
		EmailSendRequested, EmailDispatched, EmailCodeVerified, EmailCodeVerifyFailures,
		CaptchaGenerated, CaptchaVerified, CaptchaVerifyFailures,
		PointOpsEnqueued, PointOpsSucceeded, PointOpsFailed, PointFreezeTimeouts, PointHistoryPurged,
		RateLimitAllowed, RateLimitBlocked, RateLimitDryRunWouldBlock, RateLimitRedisFallback,
	} {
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

// Add 将指定增量累加到已注册指标中，用于批量清理等计数场景。
func (m *Metrics) Add(name Counter, delta uint64) {
	if m == nil || delta == 0 {
		return
	}
	if value, ok := m.values[name]; ok {
		value.Add(delta)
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
