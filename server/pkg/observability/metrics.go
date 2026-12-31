// Package observability 提供基于 Prometheus 的并发安全运行指标、独立内网指标服务与 W3C traceparent 链路追踪能力。
package observability

import (
	"database/sql"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Counter 表示已注册的累加型业务指标名称常量。
type Counter string

// Gauge 表示已注册的瞬时状态型业务指标名称常量。
type Gauge string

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
	PaymentCallbackSucceeded  Counter = "payment_callback_succeeded_total"
	PaymentCallbackFailed     Counter = "payment_callback_failed_total"
	AlertSent                 Counter = "alert_sent_total"
	AlertSendFailures         Counter = "alert_send_failures_total"
	AlertSuppressed           Counter = "alert_suppressed_total"

	OutboxPendingGauge Gauge = "outbox_pending_count"
	OutboxDeadGauge    Gauge = "outbox_dead_count"
)

var allRegisteredCounters = []Counter{
	MessagesPublished, MessagePublishFailures, MessagesRetried, MessageRetryFailures,
	MessagesProcessed, MessageProcessingFailure, MessagesDuplicate, MessagesDeadLettered,
	OutboxWritten, OutboxWriteFailures, OutboxRelayed, OutboxRelayFailures,
	OutboxDead, OutboxPurged, ProductDBPoolEvictions, ProductDBLocationMismatch, ClientTokenInvalid,
	SMSSendRequested, SMSDispatched, SMSDispatchedFailures, SMSSendLogWriteFailures, SMSSendLogsPurged, SMSCodeVerified, SMSCodeVerifyFailures,
	EmailSendRequested, EmailDispatched, EmailCodeVerified, EmailCodeVerifyFailures,
	CaptchaGenerated, CaptchaVerified, CaptchaVerifyFailures,
	PointOpsEnqueued, PointOpsSucceeded, PointOpsFailed, PointFreezeTimeouts, PointHistoryPurged,
	RateLimitAllowed, RateLimitBlocked, RateLimitDryRunWouldBlock, RateLimitRedisFallback,
	PaymentCallbackSucceeded, PaymentCallbackFailed,
	AlertSent, AlertSendFailures, AlertSuppressed,
}

var allRegisteredGauges = []Gauge{
	OutboxPendingGauge,
	OutboxDeadGauge,
}

// Metrics 维护独立 Prometheus Registry、兼容原快照的原子计数器以及 HTTP 黄金指标。
type Metrics struct {
	registry      *prometheus.Registry
	values        map[Counter]*atomic.Uint64
	promCounters  map[Counter]prometheus.Counter
	promGauges    map[Gauge]prometheus.Gauge
	httpRequests  *prometheus.CounterVec
	httpDuration  *prometheus.HistogramVec
	httpInFlight  *prometheus.GaugeVec
	dbMu          sync.Mutex
	registeredDBs map[string]struct{}
}

// NewMetrics 创建独立 Registry 的 Prometheus 指标实例并注册 Go/进程采集器、全部业务计数器与 HTTP 黄金指标。
func NewMetrics() *Metrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	values := make(map[Counter]*atomic.Uint64, len(allRegisteredCounters))
	promCounters := make(map[Counter]prometheus.Counter, len(allRegisteredCounters))
	for _, name := range allRegisteredCounters {
		values[name] = &atomic.Uint64{}
		counter := prometheus.NewCounter(prometheus.CounterOpts{
			Name: string(name),
			Help: "Application business counter: " + string(name),
		})
		reg.MustRegister(counter)
		promCounters[name] = counter
	}

	promGauges := make(map[Gauge]prometheus.Gauge, len(allRegisteredGauges))
	for _, name := range allRegisteredGauges {
		gauge := prometheus.NewGauge(prometheus.GaugeOpts{
			Name: string(name),
			Help: "Application business gauge: " + string(name),
		})
		reg.MustRegister(gauge)
		promGauges[name] = gauge
	}

	httpRequests := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Total number of HTTP requests handled by service, method, route and status code.",
	}, []string{"service", "method", "route", "status"})

	httpDuration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "HTTP request latency distribution in seconds.",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
	}, []string{"service", "method", "route"})

	httpInFlight := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "http_requests_in_flight",
		Help: "Current number of in-flight HTTP requests per service.",
	}, []string{"service"})

	reg.MustRegister(httpRequests, httpDuration, httpInFlight)

	return &Metrics{
		registry:      reg,
		values:        values,
		promCounters:  promCounters,
		promGauges:    promGauges,
		httpRequests:  httpRequests,
		httpDuration:  httpDuration,
		httpInFlight:  httpInFlight,
		registeredDBs: make(map[string]struct{}),
	}
}

// Increment 将已注册计数器加 1，并同步写入 Prometheus Counter；未知名称安全忽略。
func (m *Metrics) Increment(name Counter) {
	if m == nil {
		return
	}
	if value, ok := m.values[name]; ok {
		value.Add(1)
	}
	if counter, ok := m.promCounters[name]; ok {
		counter.Inc()
	}
}

// Add 将指定增量累加到已注册计数器及 Prometheus Counter，用于批量清理与告警等场景。
func (m *Metrics) Add(name Counter, delta uint64) {
	if m == nil || delta == 0 {
		return
	}
	if value, ok := m.values[name]; ok {
		value.Add(delta)
	}
	if counter, ok := m.promCounters[name]; ok {
		counter.Add(float64(delta))
	}
}

// Value 读取单个已注册计数器的当前无锁快照值，供 Worker 巡检计算窗口增量。
func (m *Metrics) Value(name Counter) uint64 {
	if m == nil {
		return 0
	}
	if value, ok := m.values[name]; ok {
		return value.Load()
	}
	return 0
}

// SetGauge 更新已注册瞬时状态指标（如 Outbox 待补发/死信队列积压量）。
func (m *Metrics) SetGauge(name Gauge, value float64) {
	if m == nil {
		return
	}
	if gauge, ok := m.promGauges[name]; ok {
		gauge.Set(value)
	}
}

// IncHTTPInFlight 递增指定服务当前在途 HTTP 请求数。
func (m *Metrics) IncHTTPInFlight(service string) {
	if m == nil || m.httpInFlight == nil {
		return
	}
	m.httpInFlight.WithLabelValues(normalizeLabel(service)).Inc()
}

// DecHTTPInFlight 递减指定服务当前在途 HTTP 请求数。
func (m *Metrics) DecHTTPInFlight(service string) {
	if m == nil || m.httpInFlight == nil {
		return
	}
	m.httpInFlight.WithLabelValues(normalizeLabel(service)).Dec()
}

// ObserveHTTPRequest 记录单次 HTTP 请求的状态码计数与耗时直方图。
func (m *Metrics) ObserveHTTPRequest(service, method, route string, status int, duration time.Duration) {
	if m == nil || m.httpRequests == nil || m.httpDuration == nil {
		return
	}
	svc := normalizeLabel(service)
	rt := normalizeRoute(route)
	m.httpRequests.WithLabelValues(svc, method, rt, strconv.Itoa(status)).Inc()
	m.httpDuration.WithLabelValues(svc, method, rt).Observe(duration.Seconds())
}

// RegisterDBStats 将标准 database/sql 连接池状态注册到当前 Prometheus Registry（同名幂等防重复注册）。
func (m *Metrics) RegisterDBStats(dbName string, db *sql.DB) {
	if m == nil || db == nil || dbName == "" {
		return
	}
	m.dbMu.Lock()
	defer m.dbMu.Unlock()
	if _, exists := m.registeredDBs[dbName]; exists {
		return
	}
	if err := m.registry.Register(collectors.NewDBStatsCollector(db, dbName)); err == nil {
		m.registeredDBs[dbName] = struct{}{}
	}
}

// Handler 返回标准 Prometheus 文本格式导出 HTTP Handler，供独立内网 /metrics 服务挂载。
func (m *Metrics) Handler() http.Handler {
	if m == nil || m.registry == nil {
		return http.NotFoundHandler()
	}
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{
		EnableOpenMetrics: true,
	})
}

// Snapshot 返回当前固定业务计数器快照，保持与旧版单测及日志导出完全兼容。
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

// normalizeLabel 为缺失标签值提供兜底占位符，避免产生空标签维度。
func normalizeLabel(v string) string {
	if v == "" {
		return "unknown"
	}
	return v
}

// normalizeRoute 对未命中任何注册路由的请求路径统一归类，防止高基数标签耗尽内存。
func normalizeRoute(route string) string {
	if route == "" {
		return "UNMATCHED"
	}
	return route
}
