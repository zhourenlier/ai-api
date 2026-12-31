package unit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/auth"
	"project.com/pkg/httpmw"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/pkg/sms"
	apiv1 "project.com/services/api/api/v1"
	apimodel "project.com/services/api/model"
	"project.com/services/worker/consumer"
	"project.com/services/worker/consumer/handlers"
)

type memoryProcessedRepo struct {
	seen map[string]bool
}

func (m *memoryProcessedRepo) IsProcessed(_ context.Context, consumerName, messageID string) (bool, error) {
	return m.seen[consumerName+":"+messageID], nil
}

func (m *memoryProcessedRepo) MarkProcessed(_ context.Context, consumerName, messageID string) (bool, error) {
	key := consumerName + ":" + messageID
	if m.seen[key] {
		return false, nil
	}
	m.seen[key] = true
	return true, nil
}

type stubSMSSender struct {
	provider string
	calls    int
	last     sms.Message
	result   sms.SendResult
	err      error
}

func (s *stubSMSSender) Provider() string {
	if s.provider != "" {
		return s.provider
	}
	return conf.SMSProviderLog
}

func (s *stubSMSSender) Send(_ context.Context, msg sms.Message) (sms.SendResult, error) {
	s.calls++
	s.last = msg
	return s.result, s.err
}

type stubSmsService struct {
	lastInput apimodel.SmsSendInput
	result    apimodel.SmsSendResult
	err       error
}

func (s *stubSmsService) Send(_ context.Context, _ apimodel.ProductTarget, input apimodel.SmsSendInput, _ string) (apimodel.SmsSendResult, error) {
	s.lastInput = input
	if s.err != nil {
		return apimodel.SmsSendResult{}, s.err
	}
	return s.result, nil
}

func TestSMSModelRulesAndRedisKeys(t *testing.T) {
	if phone, msg := sharedmodel.ValidatePhone(" +8613800138000 "); msg != "" || phone != "+8613800138000" {
		t.Fatalf("expected valid phone, got phone=%q msg=%q", phone, msg)
	}
	if _, msg := sharedmodel.ValidatePhone("abc"); msg == "" {
		t.Fatalf("expected invalid phone error")
	}
	if scene, msg := sharedmodel.ValidateSmsScene(" LOGIN "); msg != "" || scene != sharedmodel.SmsSceneLogin {
		t.Fatalf("expected login scene, got scene=%q msg=%q", scene, msg)
	}
	if scene, msg := sharedmodel.ValidateSmsScene("bind"); msg != "" || scene != sharedmodel.SmsSceneBind {
		t.Fatalf("expected bind scene, got scene=%q msg=%q", scene, msg)
	}
	if _, msg := sharedmodel.ValidateSmsScene("unknown"); msg == "" {
		t.Fatalf("expected invalid scene error")
	}
	if code, msg := sharedmodel.ValidateSmsCode(" 123456 "); msg != "" || code != "123456" {
		t.Fatalf("expected valid sms code, got code=%q msg=%q", code, msg)
	}
	if _, msg := sharedmodel.ValidateSmsCode("12ab"); msg == "" {
		t.Fatalf("expected invalid sms code error")
	}
	if !strings.HasPrefix(rediskeys.SMSIdempotency(7, "login", "13800138000", "key:with:colon"), "sms:idem:7:login:13800138000:") {
		t.Fatalf("unexpected sms idempotency key format")
	}
	degradedClient, cleanup := redisx.NewClientFromConfig(conf.Redis{Addr: ""}, nil)
	defer cleanup()
	store := redisx.NewSMSStore(degradedClient)
	if _, err := store.PrepareSend(context.Background(), redisx.SMSPrepareInput{ProductID: 7, Scene: "login", Phone: "13800138000"}); !errors.Is(err, redisx.ErrRedisUnavailable) {
		t.Fatalf("expected ErrRedisUnavailable on disabled redis, got %v", err)
	}
	if _, err := store.VerifyAndConsume(context.Background(), 7, "login", "13800138000", "123456", 5); !errors.Is(err, redisx.ErrRedisUnavailable) {
		t.Fatalf("expected ErrRedisUnavailable on disabled redis verify, got %v", err)
	}
}

func TestSMSTopologyAndRouting(t *testing.T) {
	topology := messaging.BuildTopology(conf.RabbitMQ{Prefix: "demo"})
	if len(topology.AllQueues()) != 5 {
		t.Fatalf("expected 5 queues (platform, product, sms, email, points), got %d", len(topology.AllQueues()))
	}
	if topology.SMS.WorkQueue != "demo.sms.worker" || topology.SMS.RetryQueue != "demo.sms.worker.retry" || topology.SMS.DeadQueue != "demo.sms.worker.dead" {
		t.Fatalf("unexpected sms queue names: %+v", topology.SMS)
	}
	if topology.SMS.BindingKey != "sms.#" {
		t.Fatalf("expected sms.# binding, got %q", topology.SMS.BindingKey)
	}
	spec, ok := topology.QueueByName(messaging.DomainSMS)
	if !ok || spec.WorkQueue != "demo.sms.worker" {
		t.Fatalf("expected QueueByName(sms) to resolve demo.sms.worker, got %+v ok=%v", spec, ok)
	}
	rk, err := messaging.BuildRoutingKey(messaging.EventSMSSendRequested, messaging.QueueModeShared, "test")
	if err != nil || rk != messaging.EventSMSSendRequested {
		t.Fatalf("unexpected sms routing key: %q, err=%v", rk, err)
	}
	validEvent := messaging.Event{
		ID:         "sms-evt-1",
		Type:       messaging.EventSMSSendRequested,
		Version:    1,
		OccurredAt: time.Now(),
		ProductID:  7,
	}
	if err := validEvent.Validate(); err != nil {
		t.Fatalf("expected valid product-tagged sms event, got %v", err)
	}
}

func TestLogSenderLogsPlaintextCodeAndValidatesInput(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	sender := sms.NewLogSender(logger, true)
	if _, err := sender.Send(context.Background(), sms.Message{
		MessageID:     "msg-sms-1",
		ProductID:     7,
		ProductKey:    "test",
		Phone:         "13800138000",
		Scene:         sharedmodel.SmsSceneLogin,
		Code:          "654321",
		ExpireSeconds: 300,
	}); err != nil {
		t.Fatalf("expected LogSender.Send success, got %v", err)
	}
	output := buf.String()
	if !strings.Contains(output, `"msg":"sms.code.dispatched"`) || !strings.Contains(output, `"code":"654321"`) || !strings.Contains(output, `"phone":"13800138000"`) {
		t.Fatalf("expected structured sms log with plaintext code, got: %s", output)
	}
	var maskedBuf bytes.Buffer
	maskedSender := sms.NewLogSender(slog.New(slog.NewJSONHandler(&maskedBuf, nil)), false)
	if _, err := maskedSender.Send(context.Background(), sms.Message{
		MessageID: "msg-sms-2",
		Phone:     "13800138000",
		Scene:     sharedmodel.SmsSceneBind,
		Code:      "112233",
	}); err != nil {
		t.Fatalf("expected masked LogSender.Send success, got %v", err)
	}
	if strings.Contains(maskedBuf.String(), "112233") || !strings.Contains(maskedBuf.String(), "[MASKED]") {
		t.Fatalf("expected masked code in log when logCodeEnabled=false, got: %s", maskedBuf.String())
	}
	if _, err := sender.Send(context.Background(), sms.Message{Phone: "", Scene: "login", Code: "123456"}); !sms.IsPermanent(err) {
		t.Fatalf("expected permanent error for missing phone, got %v", err)
	}
}

func TestSMSConsumerUsesMasterIdempotencyAndErrorClassification(t *testing.T) {
	processed := &memoryProcessedRepo{seen: make(map[string]bool)}
	sender := &stubSMSSender{}
	metrics := observability.NewMetrics()
	handler := handlers.NewSmsSendHandler(sender, metrics, nil)
	registry, err := consumer.NewRegistry(handler)
	if err != nil {
		t.Fatalf("new registry: %v", err)
	}
	processor := consumer.NewEventProcessor(processed, registry)
	payload, _ := json.Marshal(messaging.SMSSendPayload{
		ProductKey:    "test",
		Phone:         "13800138000",
		Scene:         sharedmodel.SmsSceneLogin,
		Code:          "888999",
		ExpireSeconds: 300,
	})
	event := messaging.Event{
		ID:            "sms-idem-001",
		Type:          messaging.EventSMSSendRequested,
		Version:       1,
		OccurredAt:    time.Now(),
		CorrelationID: "req-1",
		ProductID:     9,
		Payload:       payload,
	}
	body, _ := json.Marshal(event)
	processor.Process(context.Background(), body)
	processor.Process(context.Background(), body)
	if sender.calls != 1 {
		t.Fatalf("expected sms sender called exactly once due to master idempotency, got %d", sender.calls)
	}
	if snap := metrics.Snapshot(); snap[string(observability.SMSDispatched)] != 1 {
		t.Fatalf("expected sms_dispatched_total=1, got %d", snap[string(observability.SMSDispatched)])
	}

	// 永久拒绝错误必须被标记为 consumer.IsPermanent，瞬时错误保持可重试
	permHandler := handlers.NewSmsSendHandler(&stubSMSSender{err: sms.ErrProviderRejected}, nil, nil)
	if err := permHandler.Handle(context.Background(), event); !consumer.IsPermanent(err) {
		t.Fatalf("expected permanent error for ErrProviderRejected, got %v", err)
	}
	transientHandler := handlers.NewSmsSendHandler(&stubSMSSender{err: errors.New("upstream timeout")}, nil, nil)
	if err := transientHandler.Handle(context.Background(), event); err == nil || consumer.IsPermanent(err) {
		t.Fatalf("expected retryable transient error, got %v", err)
	}
}

func TestSMSAndPhoneLoginHTTPRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	verifier := auth.New(&conf.Configs{
		JwtAuth: conf.JwtAuth{
			Key:           "unit-test-secret-key-at-least-32-chars",
			ExpireTimeout: time.Hour,
		},
	})
	productResolver := httpmw.NewProductResolverMiddleware(&stubProductLookup{
		items: map[string]httpmw.ProductContext{
			"test": {ID: 7, Key: "test", DBName: "project_test", Status: sharedmodel.ProductStatusReady},
		},
	})
	smsStub := &stubSmsService{
		result: apimodel.SmsSendResult{
			MessageID:       "msg-http-001",
			Scene:           sharedmodel.SmsSceneLogin,
			CooldownSeconds: 60,
			ExpireSeconds:   300,
		},
	}
	userSrv := apiv1.NewUserServer(&stubUserService{verifier: verifier})
	smsSrv := apiv1.NewSmsServer(smsStub)

	router := gin.New()
	group := router.Group("/api/v1", productResolver.Handler(), httpmw.NewOptionalUserAuthMiddleware(verifier, nil, nil).Handler(), httpmw.NewDeviceResolverMiddleware().Handler())
	group.POST("/sms/send", smsSrv.Send)
	group.POST("/users/login/phone", userSrv.LoginByPhone)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/sms/send", strings.NewReader(`{"phone":"13500135000","scene":"login","idempotencyKey":"idem-001"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Product-Key", "test")
	req.Header.Set("X-Device-Code", "dev-http-01")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"messageId":"msg-http-001"`) {
		t.Fatalf("expected 200 with messageId for /api/v1/sms/send, got %d body=%s", w.Code, w.Body.String())
	}
	if smsStub.lastInput.IdempotencyKey != "idem-001" || smsStub.lastInput.Scene != "login" {
		t.Fatalf("unexpected parsed SmsSendInput: %+v", smsStub.lastInput)
	}

	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/users/login/phone", strings.NewReader(`{"phone":"13500135000","code":"123456"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginReq.Header.Set("X-Product-Key", "test")
	loginReq.Header.Set("X-Device-Code", "dev-http-01")
	loginW := httptest.NewRecorder()
	router.ServeHTTP(loginW, loginReq)
	if loginW.Code != http.StatusOK || !strings.Contains(loginW.Body.String(), `"accessToken"`) {
		t.Fatalf("expected 200 with accessToken for /api/v1/users/login/phone, got %d body=%s", loginW.Code, loginW.Body.String())
	}
}
