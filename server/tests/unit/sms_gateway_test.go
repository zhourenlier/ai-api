package unit

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rabbitmq/amqp091-go"
	"project.com/conf"
	productdata "project.com/data/product"
	sharedmodel "project.com/model"
	"project.com/pkg/httpmw"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/pkg/sms"
	adminapi "project.com/services/admin/api"
	adminv1 "project.com/services/admin/api/v1"
	adminmodel "project.com/services/admin/model"
	"project.com/services/worker/consumer"
	"project.com/services/worker/consumer/handlers"
)

type memorySMSSendStore struct {
	mu       sync.Mutex
	setting  sharedmodel.SMSSetting
	logs     []handlers.SMSSendLogInput
	writeErr error
	logCtxOK bool
}

func (m *memorySMSSendStore) LoadProductSMSSetting(_ context.Context, _ int) (sharedmodel.SMSSetting, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.setting, nil
}

func (m *memorySMSSendStore) RecordSMSSendLog(ctx context.Context, _ int, input handlers.SMSSendLogInput) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.logCtxOK = ctx.Err() == nil
	if m.writeErr != nil {
		return m.writeErr
	}
	m.logs = append(m.logs, input)
	return nil
}

type stubAdminSMSService struct {
	logs       []adminmodel.SMSSendLog
	detail     adminmodel.ProductSMSSettingDetail
	lastFilter adminmodel.SMSSendLogFilter
	lastSaved  adminmodel.ProductSMSSetting
}

func (s *stubAdminSMSService) ListLogs(_ context.Context, _ int, filter adminmodel.SMSSendLogFilter, _ adminmodel.Page) ([]adminmodel.SMSSendLog, int, error) {
	s.lastFilter = filter
	return s.logs, len(s.logs), nil
}

func (s *stubAdminSMSService) GetSetting(_ context.Context, _ int) (adminmodel.ProductSMSSettingDetail, error) {
	return s.detail, nil
}

func (s *stubAdminSMSService) UpdateSetting(_ context.Context, _ int, input adminmodel.ProductSMSSetting, _ int) (adminmodel.ProductSMSSettingDetail, error) {
	s.lastSaved = input
	next := s.detail
	next.Product = input
	return next, nil
}

type recordingRetryPublisher struct {
	mu           sync.Mutex
	retriedQueue []string
	delayedCalls []time.Duration
}

func (r *recordingRetryPublisher) RetryToQueue(_ context.Context, retryQueue string, _ messaging.Event, _ amqp091.Delivery) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.retriedQueue = append(r.retriedQueue, retryQueue)
	return nil
}

func (r *recordingRetryPublisher) RetryDelayed(_ context.Context, _ messaging.Event, _ amqp091.Delivery, delay time.Duration) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.delayedCalls = append(r.delayedCalls, delay)
	return nil
}

type dummyAcknowledger struct {
	acked  int
	nacked int
}

func (a *dummyAcknowledger) Ack(uint64, bool) error        { a.acked++; return nil }
func (a *dummyAcknowledger) Nack(uint64, bool, bool) error { a.nacked++; return nil }
func (a *dummyAcknowledger) Reject(uint64, bool) error     { return nil }

func TestAliyunSMSSenderACS3AndErrorClassification(t *testing.T) {
	var capturedAuth, capturedAction, capturedVersion, capturedPhone, capturedSign, capturedTpl, capturedParam string
	var mode string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		capturedAuth = r.Header.Get("Authorization")
		capturedAction = r.Header.Get("x-acs-action")
		capturedVersion = r.Header.Get("x-acs-version")
		capturedPhone = form.Get("PhoneNumbers")
		capturedSign = form.Get("SignName")
		capturedTpl = form.Get("TemplateCode")
		capturedParam = form.Get("TemplateParam")

		w.Header().Set("Content-Type", "application/json")
		switch mode {
		case "ok":
			_, _ = w.Write([]byte(`{"Code":"OK","Message":"OK","RequestId":"ali-req-001","BizId":"ali-biz-001"}`))
		case "perm":
			_, _ = w.Write([]byte(`{"Code":"isv.SMS_SIGNATURE_ILLEGAL","Message":"签名不合法","RequestId":"ali-req-perm"}`))
		case "transient_503":
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"Code":"isp.SYSTEM_ERROR","Message":"系统繁忙","RequestId":"ali-req-503"}`))
		case "throttling":
			_, _ = w.Write([]byte(`{"Code":"Throttling.User","Message":"触发流控","RequestId":"ali-req-429"}`))
		}
	}))
	defer srv.Close()

	cfg := conf.SMS{
		Provider:    conf.SMSProviderAliyun,
		HTTPTimeout: 2 * time.Second,
		Aliyun: conf.AliyunSMSConfig{
			Endpoint:         srv.URL,
			CodeParamKey:     "code",
			ExpireMinutesKey: "min",
		},
	}
	// 留空 sms.aliyun AK/SK 时自动继承一级 aliyun 凭证
	topAliyun := conf.Aliyun{
		AccessKeyID:     "LTAI-TOP-AK",
		AccessKeySecret: "TOP-SECRET-KEY",
	}
	sender := sms.NewAliyunSender(cfg, topAliyun, "dev")

	mode = "ok"
	res, err := sender.Send(context.Background(), sms.Message{
		MessageID:     "m-ali-1",
		Phone:         "+8613800138000",
		Scene:         sharedmodel.SmsSceneLogin,
		Code:          "654321",
		ExpireSeconds: 300,
		SignName:      "测试签名",
		TemplateID:    "SMS_LOGIN_001",
	})
	if err != nil {
		t.Fatalf("expected aliyun Send ok, got %v", err)
	}
	if res.Provider != conf.SMSProviderAliyun || res.ProviderRequestID != "ali-req-001" || res.ProviderSerialNo != "ali-biz-001" {
		t.Fatalf("unexpected aliyun SendResult: %+v", res)
	}
	if !strings.HasPrefix(capturedAuth, "ACS3-HMAC-SHA256 Credential=LTAI-TOP-AK,SignedHeaders=") || !strings.Contains(capturedAuth, ",Signature=") {
		t.Fatalf("invalid ACS3 Authorization header: %q", capturedAuth)
	}
	if capturedAction != "SendSms" || capturedVersion != "2017-05-25" {
		t.Fatalf("unexpected acs headers action=%q version=%q", capturedAction, capturedVersion)
	}
	if capturedPhone != "13800138000" {
		t.Fatalf("expected +86 stripped for aliyun mainland phone, got %q", capturedPhone)
	}
	if capturedSign != "测试签名" || capturedTpl != "SMS_LOGIN_001" || !strings.Contains(capturedParam, `"code":"654321"`) || !strings.Contains(capturedParam, `"min":"5"`) {
		t.Fatalf("unexpected aliyun form params: sign=%q tpl=%q param=%q", capturedSign, capturedTpl, capturedParam)
	}

	mode = "perm"
	_, err = sender.Send(context.Background(), sms.Message{
		Phone: "13800138000", Scene: "login", Code: "123456", SignName: "错签", TemplateID: "SMS_1",
	})
	if !sms.IsPermanent(err) {
		t.Fatalf("expected isv.SMS_SIGNATURE_ILLEGAL to be permanent, got %v", err)
	}
	code, _, reqID, _ := sms.ExtractErrorMeta(err)
	if code != "isv.SMS_SIGNATURE_ILLEGAL" || reqID != "ali-req-perm" {
		t.Fatalf("unexpected extracted aliyun error meta: code=%q reqID=%q", code, reqID)
	}

	mode = "transient_503"
	_, err = sender.Send(context.Background(), sms.Message{
		Phone: "13800138000", Scene: "login", Code: "123456", SignName: "签", TemplateID: "SMS_1",
	})
	if err == nil || sms.IsPermanent(err) {
		t.Fatalf("expected 503 isp.SYSTEM_ERROR to be transient, got %v", err)
	}

	mode = "throttling"
	_, err = sender.Send(context.Background(), sms.Message{
		Phone: "13800138000", Scene: "login", Code: "123456", SignName: "签", TemplateID: "SMS_1",
	})
	if err == nil || sms.IsPermanent(err) {
		t.Fatalf("expected Throttling.User to be transient, got %v", err)
	}

	// 生产环境必须强制忽略自定义 endpoint，回退至官方域名
	if ep := cfg.EffectiveAliyunEndpoint("prod"); ep != conf.DefaultAliyunSMSEndpoint {
		t.Fatalf("expected prod env to force official aliyun endpoint, got %q", ep)
	}
}

func TestTencentSMSSenderTC3AndDualLayerValidation(t *testing.T) {
	var capturedAuth, capturedAction, capturedVersion, capturedRegion string
	var capturedBody map[string]any
	var mode string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &capturedBody)
		capturedAuth = r.Header.Get("Authorization")
		capturedAction = r.Header.Get("X-TC-Action")
		capturedVersion = r.Header.Get("X-TC-Version")
		capturedRegion = r.Header.Get("X-TC-Region")

		w.Header().Set("Content-Type", "application/json")
		switch mode {
		case "ok":
			_, _ = w.Write([]byte(`{"Response":{"SendStatusSet":[{"SerialNo":"tc-ser-001","PhoneNumber":"+8613800138000","Code":"Ok","Message":"send success"}],"RequestId":"tc-req-001"}}`))
		case "top_error_perm":
			_, _ = w.Write([]byte(`{"Response":{"Error":{"Code":"AuthFailure.SignatureFailure","Message":"签名校验失败"},"RequestId":"tc-req-auth"}}`))
		case "status_error_perm":
			_, _ = w.Write([]byte(`{"Response":{"SendStatusSet":[{"SerialNo":"tc-ser-err","PhoneNumber":"+8613800138000","Code":"FailedOperation.InsufficientBalanceInSmsPackage","Message":"套餐包余量不足"}],"RequestId":"tc-req-bal"}}`))
		case "status_error_transient":
			_, _ = w.Write([]byte(`{"Response":{"SendStatusSet":[{"SerialNo":"tc-ser-to","PhoneNumber":"+8613800138000","Code":"FailedOperation.SmsSendTimeOut","Message":"网关超时"}],"RequestId":"tc-req-to"}}`))
		}
	}))
	defer srv.Close()

	cfg := conf.SMS{
		Provider:    conf.SMSProviderTencent,
		HTTPTimeout: 2 * time.Second,
		Tencent: conf.TencentSMSConfig{
			SecretID:             "TC-SID-001",
			SecretKey:            "TC-SKEY-001",
			SDKAppID:             "1400001234",
			Region:               "ap-guangzhou",
			Endpoint:             srv.URL,
			IncludeExpireMinutes: true,
		},
	}
	sender := sms.NewTencentSender(cfg, "dev")

	mode = "ok"
	res, err := sender.Send(context.Background(), sms.Message{
		MessageID:     "m-tc-1",
		Phone:         "13800138000",
		Scene:         sharedmodel.SmsSceneBind,
		Code:          "778899",
		ExpireSeconds: 300,
		SignName:      "腾讯签名",
		TemplateID:    "1000234",
	})
	if err != nil {
		t.Fatalf("expected tencent Send ok, got %v", err)
	}
	if res.Provider != conf.SMSProviderTencent || res.ProviderRequestID != "tc-req-001" || res.ProviderSerialNo != "tc-ser-001" {
		t.Fatalf("unexpected tencent SendResult: %+v", res)
	}
	if !strings.HasPrefix(capturedAuth, "TC3-HMAC-SHA256 Credential=TC-SID-001/") || !strings.Contains(capturedAuth, "/sms/tc3_request, SignedHeaders=content-type;host;x-tc-action, Signature=") {
		t.Fatalf("invalid TC3 Authorization header: %q", capturedAuth)
	}
	if capturedAction != "SendSms" || capturedVersion != "2021-01-11" || capturedRegion != "ap-guangzhou" {
		t.Fatalf("unexpected tencent headers: %q %q %q", capturedAction, capturedVersion, capturedRegion)
	}
	phones, _ := capturedBody["PhoneNumberSet"].([]any)
	if len(phones) != 1 || phones[0] != "+8613800138000" {
		t.Fatalf("expected +86 E.164 phone for tencent, got %v", phones)
	}
	params, _ := capturedBody["TemplateParamSet"].([]any)
	if len(params) != 2 || params[0] != "778899" || params[1] != "5" {
		t.Fatalf("expected [code, expireMinutes] for tencent, got %v", params)
	}

	// 双层校验：顶层 Error 为永久错误
	mode = "top_error_perm"
	if _, err := sender.Send(context.Background(), sms.Message{
		Phone: "13800138000", Scene: "bind", Code: "123456", SignName: "签", TemplateID: "1",
	}); !sms.IsPermanent(err) {
		t.Fatalf("expected AuthFailure.SignatureFailure to be permanent, got %v", err)
	}

	// 双层校验：HTTP 200 但 SendStatusSet[0].Code != "Ok"（永久错误）
	mode = "status_error_perm"
	_, err = sender.Send(context.Background(), sms.Message{
		Phone: "13800138000", Scene: "bind", Code: "123456", SignName: "签", TemplateID: "1",
	})
	if !sms.IsPermanent(err) {
		t.Fatalf("expected InsufficientBalanceInSmsPackage to be permanent, got %v", err)
	}
	errCode, _, reqID, serialNo := sms.ExtractErrorMeta(err)
	if errCode != "FailedOperation.InsufficientBalanceInSmsPackage" || reqID != "tc-req-bal" || serialNo != "tc-ser-err" {
		t.Fatalf("unexpected tencent dual-layer error meta: %q %q %q", errCode, reqID, serialNo)
	}

	// 双层校验：HTTP 200 但 SendStatusSet[0].Code 为瞬时超时错误
	mode = "status_error_transient"
	if _, err := sender.Send(context.Background(), sms.Message{
		Phone: "13800138000", Scene: "bind", Code: "123456", SignName: "签", TemplateID: "1",
	}); err == nil || sms.IsPermanent(err) {
		t.Fatalf("expected FailedOperation.SmsSendTimeOut to be transient, got %v", err)
	}

	if ep := cfg.EffectiveTencentEndpoint("production"); ep != conf.DefaultTencentSMSEndpoint {
		t.Fatalf("expected production env to force official tencent endpoint, got %q", ep)
	}
}

func TestSMSTemplateFallbackPriorityAndErrorSanitization(t *testing.T) {
	globalSign := "全局签名"
	globalLoginSign := "全局登录签名"
	globalLoginTpl := "G_LOGIN_TPL"

	// 1. 产品场景签名 > 产品默认签名 > 全局场景签名 > 全局默认签名
	sign, tpl := sharedmodel.ResolveSMSSignAndTemplate(globalSign, globalLoginSign, globalLoginTpl, sharedmodel.SMSSetting{
		SignName: "产品默认签名",
		Scenes: sharedmodel.SMSScenesSetting{
			Login: sharedmodel.SMSSceneSetting{SignName: "产品登录签名", TemplateID: "P_LOGIN_TPL"},
		},
	}, sharedmodel.SmsSceneLogin)
	if sign != "产品登录签名" || tpl != "P_LOGIN_TPL" {
		t.Fatalf("level 1 priority mismatch: sign=%q tpl=%q", sign, tpl)
	}

	// 2. 产品场景留空回退产品默认签名 + 全局场景模板
	sign, tpl = sharedmodel.ResolveSMSSignAndTemplate(globalSign, globalLoginSign, globalLoginTpl, sharedmodel.SMSSetting{
		SignName: "产品默认签名",
	}, sharedmodel.SmsSceneLogin)
	if sign != "产品默认签名" || tpl != "G_LOGIN_TPL" {
		t.Fatalf("level 2 priority mismatch: sign=%q tpl=%q", sign, tpl)
	}

	// 3. 产品全空回退全局场景签名
	sign, tpl = sharedmodel.ResolveSMSSignAndTemplate(globalSign, globalLoginSign, globalLoginTpl, sharedmodel.SMSSetting{}, sharedmodel.SmsSceneLogin)
	if sign != "全局登录签名" || tpl != "G_LOGIN_TPL" {
		t.Fatalf("level 3 priority mismatch: sign=%q tpl=%q", sign, tpl)
	}

	// 4. 全局场景签名也为空时回退全局默认签名
	sign, _ = sharedmodel.ResolveSMSSignAndTemplate(globalSign, "", globalLoginTpl, sharedmodel.SMSSetting{}, sharedmodel.SmsSceneLogin)
	if sign != "全局签名" {
		t.Fatalf("level 4 priority mismatch: sign=%q", sign)
	}

	// SanitizeErrorMessage 抹除验证码（含 JSON 与 kv 格式）、手机号、URL AK/Signature 并截断至 500 字符
	raw := `request failed for +8613912345678 AccessKeyId=LTAI12345&Signature=abcXYZ {"code":"987654"} code=654321 ` + strings.Repeat("A", 600)
	sanitized := sms.SanitizeErrorMessage(raw, "987654", "+8613912345678")
	if strings.Contains(sanitized, "987654") || strings.Contains(sanitized, "654321") || strings.Contains(sanitized, "13912345678") || strings.Contains(sanitized, "LTAI12345") || strings.Contains(sanitized, "abcXYZ") {
		t.Fatalf("expected sensitive tokens stripped, got: %s", sanitized)
	}
	if len([]rune(sanitized)) > 500 {
		t.Fatalf("expected sanitized error truncated to <= 500 runes, got %d", len([]rune(sanitized)))
	}
}

func TestWorkerSMSHandlerLoggingProtectionAndTieredRetry(t *testing.T) {
	payload, _ := json.Marshal(messaging.SMSSendPayload{
		ProductKey:    "test",
		Phone:         "13800138000",
		Scene:         sharedmodel.SmsSceneLogin,
		Code:          "445566",
		ExpireSeconds: 300,
	})
	event := messaging.Event{
		ID:            "sms-gw-001",
		Type:          messaging.EventSMSSendRequested,
		Version:       1,
		OccurredAt:    time.Now().UTC(),
		CorrelationID: "corr-1",
		ProductID:     7,
		Payload:       payload,
	}

	// 场景 1：云通道成功但写 sms_send_logs 失败 -> 必须返回 nil（ACK）且埋点，绝不重试重发短信
	metrics := observability.NewMetrics()
	store := &memorySMSSendStore{
		setting:  sharedmodel.SMSSetting{SignName: "产品签", Scenes: sharedmodel.SMSScenesSetting{Login: sharedmodel.SMSSceneSetting{TemplateID: "TPL_1"}}},
		writeErr: errors.New("db write timeout"),
	}
	sender := &stubSMSSender{
		provider: conf.SMSProviderAliyun,
		result:   sms.SendResult{Provider: conf.SMSProviderAliyun, ProviderRequestID: "req-ok-1"},
	}
	h := handlers.NewSmsSendHandler(sender, metrics, nil).WithStore(store, conf.SMS{Provider: conf.SMSProviderAliyun})
	if err := h.Handle(consumer.WithDeliveryMeta(context.Background(), consumer.DeliveryMeta{RetryCount: 0, MaxAttempts: 3}), event); err != nil {
		t.Fatalf("expected nil (ACK) when SMS succeeded despite log write failure, got %v", err)
	}
	if snap := metrics.Snapshot(); snap[string(observability.SMSSendLogWriteFailures)] != 1 || snap[string(observability.SMSDispatched)] != 1 {
		t.Fatalf("expected SMSSendLogWriteFailures=1 and SMSDispatched=1, got %v", snap)
	}

	// 场景 2：ctx 已取消（模拟网关超时）时写失败日志仍应通过 context.WithoutCancel 正常落盘
	store2 := &memorySMSSendStore{
		setting: sharedmodel.SMSSetting{SignName: "产品签", Scenes: sharedmodel.SMSScenesSetting{Login: sharedmodel.SMSSceneSetting{TemplateID: "TPL_1"}}},
	}
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	failSender := &stubSMSSender{
		provider: conf.SMSProviderAliyun,
		err:      &sms.GatewayError{Provider: conf.SMSProviderAliyun, Code: "SMS_HTTP_ERROR", Message: "context deadline exceeded for 13800138000 code 445566", Permanent: false},
	}
	h2 := handlers.NewSmsSendHandler(failSender, observability.NewMetrics(), nil).WithStore(store2, conf.SMS{Provider: conf.SMSProviderAliyun})
	err := h2.Handle(consumer.WithDeliveryMeta(cancelCtx, consumer.DeliveryMeta{RetryCount: 0, MaxAttempts: 3}), event)
	if err == nil || consumer.IsPermanent(err) {
		t.Fatalf("expected transient retryable error, got %v", err)
	}
	if !store2.logCtxOK || len(store2.logs) != 1 || store2.logs[0].Status != sharedmodel.SMSSendStatusRetrying {
		t.Fatalf("expected retrying log saved with non-canceled context, logCtxOK=%v logs=%+v", store2.logCtxOK, store2.logs)
	}
	if strings.Contains(store2.logs[0].ErrorMessage, "445566") || strings.Contains(store2.logs[0].ErrorMessage, "13800138000") {
		t.Fatalf("expected code and phone redacted in logged error message: %q", store2.logs[0].ErrorMessage)
	}

	// 场景 3：未配置签名或模板时，阿里云通道直接判定永久错误并落盘 status=3
	store3 := &memorySMSSendStore{}
	h3 := handlers.NewSmsSendHandler(sender, observability.NewMetrics(), nil).WithStore(store3, conf.SMS{Provider: conf.SMSProviderAliyun})
	err = h3.Handle(consumer.WithDeliveryMeta(context.Background(), consumer.DeliveryMeta{RetryCount: 0, MaxAttempts: 3}), event)
	if !consumer.IsPermanent(err) {
		t.Fatalf("expected permanent error for missing template, got %v", err)
	}
	if len(store3.logs) != 1 || store3.logs[0].Status != sharedmodel.SMSSendStatusFailed || store3.logs[0].ErrorCode != "SMS_TEMPLATE_NOT_CONFIGURED" {
		t.Fatalf("expected failed template log, got %+v", store3.logs)
	}

	// 场景 4：RabbitMQ 阶梯重试队列选择（15s -> 30s -> 60s）与延迟交换机模式
	topology := messaging.BuildTopology(conf.RabbitMQ{Prefix: "demo"})
	q0, d0 := topology.SMS.RetryTierForAttempt(0)
	q1, d1 := topology.SMS.RetryTierForAttempt(1)
	q2, d2 := topology.SMS.RetryTierForAttempt(2)
	if q0 != "demo.sms.worker.retry" || d0 != 15*time.Second ||
		q1 != "demo.sms.worker.retry.2" || d1 != 30*time.Second ||
		q2 != "demo.sms.worker.retry.3" || d2 != 60*time.Second {
		t.Fatalf("unexpected sms retry tiers: (%q,%v) (%q,%v) (%q,%v)", q0, d0, q1, d1, q2, d2)
	}

	recPub := &recordingRetryPublisher{}
	ack := &dummyAcknowledger{}
	ctrl := consumer.NewSpecDeliveryController(topology.SMS, recPub, false, observability.NewMetrics())
	bodyBytes, _ := json.Marshal(event)
	// 通过 Consumer 路径测试 0/1/2 次重试分别落入 .retry / .retry.2 / .retry.3
	for _, attempt := range []int32{0, 1, 2} {
		_ = ctrl
		del := amqp091.Delivery{
			Body:         bodyBytes,
			Headers:      amqp091.Table{"x-retry-count": attempt},
			Acknowledger: ack,
			DeliveryTag:  uint64(attempt + 1),
		}
		proc := consumer.NewEventProcessor(nil, mustRegistry(t, handlers.NewSmsSendHandler(failSender, nil, nil).WithStore(store2, conf.SMS{Provider: conf.SMSProviderAliyun})))
		res := proc.Process(consumer.WithDeliveryMeta(context.Background(), consumer.DeliveryMeta{RetryCount: int(attempt), MaxAttempts: 3}), del.Body)
		if _, handleErr := ctrl.Handle(context.Background(), del, res); handleErr != nil {
			t.Fatalf("handle retry attempt %d: %v", attempt, handleErr)
		}
	}
	wantQueues := []string{"demo.sms.worker.retry", "demo.sms.worker.retry.2", "demo.sms.worker.retry.3"}
	if strings.Join(recPub.retriedQueue, ",") != strings.Join(wantQueues, ",") {
		t.Fatalf("unexpected tiered retry queues: got %v want %v", recPub.retriedQueue, wantQueues)
	}

	// 开启延迟交换机时走 15s -> 30s -> 60s 延迟重投
	delayedCtrl := consumer.NewSpecDeliveryController(topology.SMS, recPub, true, observability.NewMetrics())
	for _, attempt := range []int32{0, 1, 2} {
		del := amqp091.Delivery{
			Body:         bodyBytes,
			Headers:      amqp091.Table{"x-retry-count": attempt},
			Acknowledger: ack,
			DeliveryTag:  uint64(attempt + 10),
		}
		proc := consumer.NewEventProcessor(nil, mustRegistry(t, handlers.NewSmsSendHandler(failSender, nil, nil).WithStore(store2, conf.SMS{Provider: conf.SMSProviderAliyun})))
		res := proc.Process(consumer.WithDeliveryMeta(context.Background(), consumer.DeliveryMeta{RetryCount: int(attempt), MaxAttempts: 3}), del.Body)
		if _, handleErr := delayedCtrl.Handle(context.Background(), del, res); handleErr != nil {
			t.Fatalf("handle delayed retry attempt %d: %v", attempt, handleErr)
		}
	}
	if len(recPub.delayedCalls) != 3 || recPub.delayedCalls[0] != 15*time.Second || recPub.delayedCalls[1] != 30*time.Second || recPub.delayedCalls[2] != 60*time.Second {
		t.Fatalf("unexpected delayed retry durations: %v", recPub.delayedCalls)
	}
}

func TestSMSSendLogsPartitionsAndAdminRoutes(t *testing.T) {
	loc := time.FixedZone("Asia/Shanghai", 8*3600)
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, loc)
	windows, err := productdata.BuildMonthlyPartitionWindows(productdata.TableSMSSendLogs, loc, now, 3)
	if err != nil || len(windows) != 4 || windows[0].PartitionName != "sms_send_logs_2026_12" || windows[3].PartitionName != "sms_send_logs_2027_03" {
		t.Fatalf("unexpected sms_send_logs partition windows: %+v err=%v", windows, err)
	}

	gin.SetMode(gin.TestMode)
	stubSvc := &stubAdminSMSService{
		logs: []adminmodel.SMSSendLog{
			{ID: 1, MessageID: "msg-1", Phone: "138****8000", Scene: "login", Provider: "aliyun", Status: 1, CreatedAt: now},
		},
		detail: adminmodel.ProductSMSSettingDetail{
			Global: adminmodel.GlobalSMSDefaultsView{Provider: "aliyun", SignName: "全局签"},
		},
	}
	router := gin.New()
	var checkedPerms []string
	var auditedActions []string
	adminapi.RegisterRoutes(router, httpmw.NewHealth(&conf.Configs{Server: conf.Server{Service: "admin"}}), &adminv1.Servers{
		SMS: adminv1.NewSMSServer(stubSvc),
	}, adminapi.RouteMiddlewares{
		Authenticate: func(c *gin.Context) {
			c.Set(adminmodel.PrincipalContextKey, adminmodel.Principal{AdminID: 1, Username: "root"})
			c.Next()
		},
		Authorize: func(perm string) gin.HandlerFunc {
			return func(c *gin.Context) {
				checkedPerms = append(checkedPerms, perm)
				c.Next()
			}
		},
		Audit: func(perm, action, _ string) gin.HandlerFunc {
			return func(c *gin.Context) {
				auditedActions = append(auditedActions, perm+":"+action)
				c.Next()
			}
		},
		ResolveProduct: httpmw.NewProductResolverMiddleware(&stubProductLookup{
			items: map[string]httpmw.ProductContext{
				"test": {ID: 7, Key: "test", DBName: "project_test", Status: sharedmodel.ProductStatusReady},
			},
		}).Handler(),
	})

	req1 := httptest.NewRequest(http.MethodGet, "/admin/v1/sms-logs?phone=13800138000&status=1", nil)
	req1.Header.Set("X-Product-Key", "test")
	w1 := httptest.NewRecorder()
	router.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK || !strings.Contains(w1.Body.String(), `"138****8000"`) {
		t.Fatalf("GET /admin/v1/sms-logs failed: %d %s", w1.Code, w1.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodGet, "/admin/v1/product-settings/sms", nil)
	req2.Header.Set("X-Product-Key", "test")
	w2 := httptest.NewRecorder()
	router.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK || !strings.Contains(w2.Body.String(), `"provider":"aliyun"`) {
		t.Fatalf("GET /admin/v1/product-settings/sms failed: %d %s", w2.Code, w2.Body.String())
	}

	req3 := httptest.NewRequest(http.MethodPatch, "/admin/v1/product-settings/sms", strings.NewReader(`{"signName":"产品签","scenes":{"login":{"templateId":"SMS_99"}}}`))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("X-Product-Key", "test")
	w3 := httptest.NewRecorder()
	router.ServeHTTP(w3, req3)
	if w3.Code != http.StatusOK || stubSvc.lastSaved.SignName != "产品签" || stubSvc.lastSaved.Scenes.Login.TemplateID != "SMS_99" {
		t.Fatalf("PATCH /admin/v1/product-settings/sms failed: %d %s saved=%+v", w3.Code, w3.Body.String(), stubSvc.lastSaved)
	}
	if strings.Join(checkedPerms, ",") != "product.sms.read,product.setting.read,product.setting.update" {
		t.Fatalf("unexpected checked permissions: %v", checkedPerms)
	}
	if len(auditedActions) != 1 || auditedActions[0] != "product.setting.update:product-sms-setting.update" {
		t.Fatalf("expected auditAuth on PATCH /product-settings/sms, got %v", auditedActions)
	}
}

func mustRegistry(t *testing.T, handler consumer.Handler) *consumer.Registry {
	t.Helper()
	reg, err := consumer.NewRegistry(handler)
	if err != nil {
		t.Fatalf("new registry: %v", err)
	}
	return reg
}
