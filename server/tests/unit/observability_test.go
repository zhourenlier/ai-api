package unit_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"project.com/conf"
	"project.com/pkg/alert"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
)

func TestObservabilityPrometheusMetricsAndSnapshotCompat(t *testing.T) {
	m := observability.NewMetrics()
	m.Increment(observability.MessagesPublished)
	m.Add(observability.RateLimitBlocked, 3)
	m.SetGauge(observability.OutboxDeadGauge, 2)
	m.IncHTTPInFlight("api")
	m.ObserveHTTPRequest("api", "POST", "/api/v1/users/login", 200, 35*time.Millisecond)
	m.DecHTTPInFlight("api")

	snap := m.Snapshot()
	if snap[string(observability.MessagesPublished)] != 1 {
		t.Fatalf("expected messages_published_total=1, got %d", snap[string(observability.MessagesPublished)])
	}
	if snap[string(observability.RateLimitBlocked)] != 3 {
		t.Fatalf("expected rate_limit_blocked_total=3, got %d", snap[string(observability.RateLimitBlocked)])
	}

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected /metrics 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"messages_published_total 1",
		"rate_limit_blocked_total 3",
		"outbox_dead_count 2",
		`http_requests_total{method="POST",route="/api/v1/users/login",service="api",status="200"} 1`,
		"http_request_duration_seconds_bucket",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected /metrics body to contain %q", want)
		}
	}
}

func TestMetricsServerIPWhitelist(t *testing.T) {
	enabled := true
	cfg := conf.MetricsConfig{
		Enabled:     &enabled,
		APIAddr:     "127.0.0.1:9000",
		IPWhitelist: []string{"127.0.0.1", "10.0.0.0/8"},
	}
	srv := observability.NewMetricsServer(cfg, "api", observability.NewMetrics(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if srv == nil {
		t.Fatalf("expected non-nil MetricsServer")
	}

	reqOK := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqOK.RemoteAddr = "10.1.2.3:54321"
	recOK := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected whitelisted CIDR IP 200, got %d", recOK.Code)
	}

	reqDeny := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqDeny.RemoteAddr = "203.0.113.9:54321"
	recDeny := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recDeny, reqDeny)
	if recDeny.Code != http.StatusForbidden {
		t.Fatalf("expected non-whitelisted IP 403, got %d", recDeny.Code)
	}
}

func TestW3CTraceparentParseGenerateAndContext(t *testing.T) {
	upstream := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	tc := observability.ParseOrGenerateTraceparent(upstream)
	if tc.TraceID != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("expected inherited trace id, got %q", tc.TraceID)
	}
	if tc.SpanID == "00f067aa0ba902b7" || len(tc.SpanID) != 16 {
		t.Fatalf("expected newly generated 16-hex span id, got %q", tc.SpanID)
	}
	ctx := observability.WithTraceContext(context.Background(), tc)
	if got := observability.TraceIDFromContext(ctx); got != tc.TraceID {
		t.Fatalf("TraceIDFromContext mismatch: %q", got)
	}
	if !strings.HasPrefix(observability.TraceparentFromContext(ctx), "00-"+tc.TraceID+"-") {
		t.Fatalf("unexpected formatted traceparent: %q", observability.TraceparentFromContext(ctx))
	}

	invalid := observability.ParseOrGenerateTraceparent("00-00000000000000000000000000000000-00f067aa0ba902b7-01")
	if invalid.TraceID == strings.Repeat("0", 32) || len(invalid.TraceID) != 32 {
		t.Fatalf("expected fallback valid trace id for all-zero input, got %q", invalid.TraceID)
	}
}

func TestWeComSenderAndDispatcherSilenceDedup(t *testing.T) {
	var received int32
	var lastMarkdown string
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&received, 1)
		var payload struct {
			MsgType  string `json:"msgtype"`
			Markdown struct {
				Content string `json:"content"`
			} `json:"markdown"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if payload.MsgType != "markdown" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		lastMarkdown = payload.Markdown.Content
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer mockSrv.Close()

	// Production mode must reject non-qyapi host
	if _, err := alert.NewWeComSender(mockSrv.URL+"?key=secret123", 3*time.Second, false, nil, nil); err == nil {
		t.Fatalf("expected production WeComSender to reject non-official host")
	}
	if sanitized := alert.SanitizeWebhookURL("https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abc-123"); strings.Contains(sanitized, "abc-123") {
		t.Fatalf("SanitizeWebhookURL leaked key: %s", sanitized)
	}

	sender, err := alert.NewWeComSender(mockSrv.URL+"?key=test-key", 3*time.Second, true, nil, nil)
	if err != nil {
		t.Fatalf("NewWeComSender failed: %v", err)
	}
	metrics := observability.NewMetrics()
	dedup := redisx.NewAlertDeduplicator(nil) // nil redis -> local bounded dedup fallback
	notifier := alert.NewCustomNotifier(true, "test", 5*time.Minute, sender, dedup, metrics, slog.New(slog.NewTextHandler(io.Discard, nil)))

	item := alert.Alert{
		Key:      "worker:outbox:dead",
		Title:    "Outbox 存在死信消息",
		Severity: alert.SeverityCritical,
		Service:  "worker",
		Summary:  "检测到 2 条 dead 记录",
		Fields:   map[string]string{"dead_count": "2"},
	}
	ok1, err := notifier.Notify(context.Background(), item)
	if err != nil || !ok1 {
		t.Fatalf("first notify failed: ok=%v err=%v", ok1, err)
	}
	ok2, err := notifier.Notify(context.Background(), item)
	if err != nil || ok2 {
		t.Fatalf("second dispatch within silence window should be suppressed: ok=%v err=%v", ok2, err)
	}
	if atomic.LoadInt32(&received) != 1 {
		t.Fatalf("expected 1 webhook call, got %d", received)
	}
	if !strings.Contains(lastMarkdown, "Outbox 存在死信消息") || !strings.Contains(lastMarkdown, "dead_count") {
		t.Fatalf("unexpected markdown body: %s", lastMarkdown)
	}
	if metrics.Value(observability.AlertSent) != 1 || metrics.Value(observability.AlertSuppressed) != 1 {
		t.Fatalf("unexpected alert metrics: sent=%d suppressed=%d",
			metrics.Value(observability.AlertSent), metrics.Value(observability.AlertSuppressed))
	}
}
