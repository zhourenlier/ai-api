package unit

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/auth"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	apiv1 "project.com/services/api/api/v1"
	apimodel "project.com/services/api/model"
	"project.com/services/common"
	workerhandlers "project.com/services/worker/consumer/handlers"
)

func TestOptionalAuthAndDeviceResolverMiddlewares(t *testing.T) {
	gin.SetMode(gin.TestMode)
	verifier := auth.New(&conf.Configs{
		JwtAuth: conf.JwtAuth{
			Key:           "unit-test-secret-key-at-least-32-chars",
			ExpireTimeout: time.Hour,
		},
	})
	metrics := observability.NewMetrics()
	productResolver := common.NewProductResolverMiddleware(&stubProductLookup{
		items: map[string]common.ProductContext{
			"app_a": {ID: 1, Key: "app_a", DBName: "project_app_a", Status: sharedmodel.ProductStatusReady},
		},
	})
	optionalAuth := common.NewOptionalUserAuthMiddleware(verifier, nil, metrics)
	deviceResolver := common.NewDeviceResolverMiddleware()

	router := gin.New()
	router.GET("/api/v1/echo", productResolver.Handler(), optionalAuth.Handler(), deviceResolver.Handler(), func(ctx *gin.Context) {
		principal, hasUser := common.GetUserPrincipal(ctx)
		ctx.JSON(http.StatusOK, gin.H{
			"deviceCode": common.GetDeviceCode(ctx),
			"ctxDevice":  common.DeviceCodeFromContext(ctx.Request.Context()),
			"deviceOs":   common.GetDeviceOs(ctx),
			"ctxOs":      common.DeviceOsFromContext(ctx.Request.Context()),
			"hasUser":    hasUser,
			"userId":     principal.UserID,
		})
	})

	// 1. 缺失 X-Device-Code -> 400
	req := httptest.NewRequest(http.MethodGet, "/api/v1/echo", nil)
	req.Header.Set("X-Product-Key", "app_a")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing device code status = %d, body = %s", w.Code, w.Body.String())
	}

	// 2. 携带过期/非法 Token 时公开接口不返回 401，回退采用 Header 设备码并计数 ClientTokenInvalid
	req = httptest.NewRequest(http.MethodGet, "/api/v1/echo", nil)
	req.Header.Set("X-Product-Key", "app_a")
	req.Header.Set("X-Device-Code", "dev-header-001")
	req.Header.Set("X-Device-Os", "Android")
	req.Header.Set("Authorization", "Bearer invalid.expired.token")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("invalid token on public route should fallback to 200, got %d body = %s", w.Code, w.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["deviceCode"] != "dev-header-001" || body["hasUser"] != false || body["deviceOs"] != float64(messaging.DeviceOsAndroid) {
		t.Fatalf("unexpected fallback body: %#v", body)
	}
	if metrics.Snapshot()[string(observability.ClientTokenInvalid)] == 0 {
		t.Fatal("expected ClientTokenInvalid metric increment")
	}

	// 3. 携带有效登录 Token 时，使用 Token 内的 deviceCode 覆盖 Header 值，非法 X-Device-Os 归一为 0
	token, _, err := verifier.IssueUser(auth.UserTokenInput{
		UserID: 42, ProductID: 1, SessionID: "sess-1", TokenGen: 1, DeviceCode: "dev-token-override-999",
	})
	if err != nil {
		t.Fatalf("IssueUser failed: %v", err)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/echo", nil)
	req.Header.Set("X-Product-Key", "app_a")
	req.Header.Set("X-Device-Code", "dev-header-001")
	req.Header.Set("X-Device-Os", "xyz-unknown")
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("token override status = %d, body = %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["deviceCode"] != "dev-token-override-999" || body["ctxDevice"] != "dev-token-override-999" || body["deviceOs"] != float64(0) {
		t.Fatalf("expected token deviceCode override & unknown os=0, got %#v", body)
	}

	// 4. 合法但跨产品 Token -> 401
	otherToken, _, _ := verifier.IssueUser(auth.UserTokenInput{
		UserID: 42, ProductID: 2, SessionID: "sess-2", TokenGen: 1, DeviceCode: "dev-other",
	})
	req = httptest.NewRequest(http.MethodGet, "/api/v1/echo", nil)
	req.Header.Set("X-Product-Key", "app_a")
	req.Header.Set("X-Device-Code", "dev-header-001")
	req.Header.Set("Authorization", "Bearer "+otherToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("cross-product token status = %d", w.Code)
	}
}

type stubUserService struct {
	verifier *auth.Verifier
}

func (s *stubUserService) Register(_ context.Context, _ apimodel.ProductTarget, input apimodel.UserRegisterInput, _ string) (apimodel.User, error) {
	return apimodel.User{ID: 10, Username: input.Username, Nickname: input.Nickname, Status: apimodel.UserStatusEnabled}, nil
}

func (s *stubUserService) Login(_ context.Context, target apimodel.ProductTarget, input apimodel.UserLoginInput) (apimodel.UserLoginResult, error) {
	token, expiresAt, err := s.verifier.IssueUser(auth.UserTokenInput{
		UserID: 10, ProductID: target.ID, SessionID: "sess-login", TokenGen: 1, DeviceCode: input.DeviceCode,
	})
	if err != nil {
		return apimodel.UserLoginResult{}, err
	}
	return apimodel.UserLoginResult{
		Tokens: apimodel.UserTokenPair{
			AccessToken:      token,
			AccessExpiresAt:  expiresAt,
			RefreshToken:     "sess-login.secret",
			RefreshExpiresAt: expiresAt.Add(24 * time.Hour),
		},
		User: apimodel.User{ID: 10, Username: input.Username, Nickname: "tester", Status: apimodel.UserStatusEnabled},
	}, nil
}

func (s *stubUserService) LoginByPhone(ctx context.Context, target apimodel.ProductTarget, input apimodel.UserPhoneLoginInput, _ string) (apimodel.UserLoginResult, error) {
	return s.Login(ctx, target, apimodel.UserLoginInput{
		Username:   "p_" + input.Phone,
		DeviceCode: input.DeviceCode,
		Os:         input.Os,
		IP:         input.IP,
		UserAgent:  input.UserAgent,
	})
}

func (s *stubUserService) LoginByEmail(ctx context.Context, target apimodel.ProductTarget, input apimodel.UserEmailLoginInput, _ string) (apimodel.UserLoginResult, error) {
	return s.Login(ctx, target, apimodel.UserLoginInput{
		Username:   "e_" + input.Email,
		DeviceCode: input.DeviceCode,
		Os:         input.Os,
		IP:         input.IP,
		UserAgent:  input.UserAgent,
	})
}

func (s *stubUserService) BindEmail(_ context.Context, _ apimodel.ProductTarget, userID int, input apimodel.UserEmailBindInput) (apimodel.User, error) {
	email := input.Email
	return apimodel.User{ID: userID, Username: "alice", Email: &email, Nickname: "Alice", Status: apimodel.UserStatusEnabled}, nil
}

func (s *stubUserService) RefreshToken(_ context.Context, _ apimodel.ProductTarget, _ apimodel.UserRefreshInput) (apimodel.UserTokenPair, error) {
	return apimodel.UserTokenPair{}, nil
}

func (s *stubUserService) Logout(_ context.Context, _ apimodel.ProductTarget, _ int, _ string) error {
	return nil
}

func (s *stubUserService) Get(_ context.Context, _ apimodel.ProductTarget, userID int) (apimodel.User, error) {
	return apimodel.User{ID: userID, Username: "alice", Nickname: "Alice", Status: apimodel.UserStatusEnabled}, nil
}

func (s *stubUserService) UpdateProfile(_ context.Context, _ apimodel.ProductTarget, userID int, _ apimodel.UserProfileUpdateInput) (apimodel.User, error) {
	return apimodel.User{ID: userID, Username: "alice", Nickname: "Alice", Status: apimodel.UserStatusEnabled}, nil
}

func (s *stubUserService) ChangePassword(_ context.Context, _ apimodel.ProductTarget, _ int, _ apimodel.UserPasswordChangeInput) error {
	return nil
}

func (s *stubUserService) CancelSelf(_ context.Context, _ apimodel.ProductTarget, _ int, _ apimodel.UserCancelInput) error {
	return nil
}

func TestUserLoginAndAuthProtectedRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	verifier := auth.New(&conf.Configs{
		JwtAuth: conf.JwtAuth{
			Key:           "unit-test-secret-key-at-least-32-chars",
			ExpireTimeout: time.Hour,
		},
	})
	productResolver := common.NewProductResolverMiddleware(&stubProductLookup{
		items: map[string]common.ProductContext{
			"app_a": {ID: 7, Key: "app_a", DBName: "project_app_a", Status: sharedmodel.ProductStatusReady},
		},
	})
	optionalAuth := common.NewOptionalUserAuthMiddleware(verifier, nil, observability.NewMetrics())
	deviceResolver := common.NewDeviceResolverMiddleware()
	userSrv := apiv1.NewUserServer(&stubUserService{verifier: verifier})

	router := gin.New()
	group := router.Group("/api/v1", productResolver.Handler(), optionalAuth.Handler(), deviceResolver.Handler())
	group.POST("/users/login", userSrv.Login)
	group.GET("/users/me", common.RequireUserAuth(), userSrv.Me)
	group.GET("/users/:id", common.RequireUserAuth(), userSrv.Get)

	// 1. 未登录访问 /users/me -> 401
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	req.Header.Set("X-Product-Key", "app_a")
	req.Header.Set("X-Device-Code", "dev-login-001")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated /users/me, got %d", w.Code)
	}

	// 2. 登录签发带 deviceCode 的 Token
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/users/login", bytes.NewBufferString(`{"username":"alice","password":"Password123"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginReq.Header.Set("X-Product-Key", "app_a")
	loginReq.Header.Set("X-Device-Code", "dev-login-001")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, loginReq)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 login, got %d body=%s", w.Code, w.Body.String())
	}
	var loginEnv struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &loginEnv)
	claims, err := verifier.ParseUser(loginEnv.Data.Token)
	if err != nil || claims.UserID != 10 || claims.DeviceCode != "dev-login-001" {
		t.Fatalf("unexpected issued claims: %+v err=%v", claims, err)
	}

	// 3. 访问他人 /users/99 -> 403；访问本人 /users/10 与 /users/me -> 200
	otherReq := httptest.NewRequest(http.MethodGet, "/api/v1/users/99", nil)
	otherReq.Header.Set("X-Product-Key", "app_a")
	otherReq.Header.Set("X-Device-Code", "dev-other")
	otherReq.Header.Set("Authorization", "Bearer "+loginEnv.Data.Token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, otherReq)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 accessing other user, got %d", w.Code)
	}

	selfReq := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	selfReq.Header.Set("X-Product-Key", "app_a")
	selfReq.Header.Set("X-Device-Code", "dev-other")
	selfReq.Header.Set("Authorization", "Bearer "+loginEnv.Data.Token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, selfReq)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 accessing /users/me, got %d", w.Code)
	}
}

type stubEventService struct {
	lastTarget apimodel.ProductTarget
	lastInput  apimodel.SourceEventReportInput
}

func (s *stubEventService) Report(_ context.Context, target apimodel.ProductTarget, input apimodel.SourceEventReportInput, _ string) (apimodel.SourceEventReportResult, error) {
	if !messaging.IsValidSourceEventType(input.EventType) {
		return apimodel.SourceEventReportResult{}, apimodel.NewError(apimodel.ErrorInvalid, "INVALID_EVENT_TYPE", "不支持的事件类型")
	}
	s.lastTarget = target
	s.lastInput = input
	return apimodel.SourceEventReportResult{
		MessageID:  "msg-accepted-1",
		EventType:  input.EventType,
		DeviceCode: input.DeviceCode,
		Accepted:   true,
	}, nil
}

func TestSourceEventReportHTTPWithTokenDeviceOverrideAndOs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	verifier := auth.New(&conf.Configs{
		JwtAuth: conf.JwtAuth{
			Key:           "unit-test-secret-key-at-least-32-chars",
			ExpireTimeout: time.Hour,
		},
	})
	svc := &stubEventService{}
	srv := apiv1.NewEventServer(svc)
	productResolver := common.NewProductResolverMiddleware(&stubProductLookup{
		items: map[string]common.ProductContext{
			"app_a": {ID: 7, Key: "app_a", DBName: "project_app_a", Status: sharedmodel.ProductStatusReady, QueueMode: messaging.QueueModeShared},
		},
	})
	optionalAuth := common.NewOptionalUserAuthMiddleware(verifier, nil, observability.NewMetrics())
	deviceResolver := common.NewDeviceResolverMiddleware()

	router := gin.New()
	router.POST("/api/v1/events/report", productResolver.Handler(), optionalAuth.Handler(), deviceResolver.Handler(), srv.Report)

	token, _, _ := verifier.IssueUser(auth.UserTokenInput{
		UserID: 10, ProductID: 7, SessionID: "sess-report", TokenGen: 1, DeviceCode: "dev-from-token-888",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/events/report", bytes.NewBufferString(`{"source":"baidu_sem","eventType":8}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Product-Key", "app_a")
	req.Header.Set("X-Device-Code", "dev-from-header-111")
	req.Header.Set("X-Device-Os", "2")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted, got %d body=%s", w.Code, w.Body.String())
	}
	if svc.lastTarget.ID != 7 || svc.lastInput.EventType != messaging.SourceEventOrder || svc.lastInput.DeviceCode != "dev-from-token-888" || svc.lastInput.Os != messaging.DeviceOsIOS {
		t.Fatalf("unexpected service call: target=%+v input=%+v", svc.lastTarget, svc.lastInput)
	}

	// 过期 Token 上报仍返回 202 Accepted（不丢事件）
	expiredReq := httptest.NewRequest(http.MethodPost, "/api/v1/events/report", bytes.NewBufferString(`{"source":"baidu_sem","eventType":6}`))
	expiredReq.Header.Set("Content-Type", "application/json")
	expiredReq.Header.Set("X-Product-Key", "app_a")
	expiredReq.Header.Set("X-Device-Code", "dev-from-header-111")
	expiredReq.Header.Set("Authorization", "Bearer expired.token.value")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, expiredReq)
	if w.Code != http.StatusAccepted || svc.lastInput.DeviceCode != "dev-from-header-111" {
		t.Fatalf("expected expired token report to fallback to header deviceCode, got status=%d input=%+v", w.Code, svc.lastInput)
	}
}

type stubSourceEventStore struct {
	inputs []workerhandlers.SourceEventRecordInput
}

func (s *stubSourceEventStore) RecordSourceEventIdempotent(_ context.Context, input workerhandlers.SourceEventRecordInput) (bool, int, error) {
	s.inputs = append(s.inputs, input)
	return false, 1, nil
}

func TestSourceEventRulesHandlerAndDeviceOsParsing(t *testing.T) {
	// 1. DeviceOs 解析矩阵
	if messaging.ParseDeviceOs("Android") != messaging.DeviceOsAndroid ||
		messaging.ParseDeviceOs("2") != messaging.DeviceOsIOS ||
		messaging.ParseDeviceOs("") != messaging.DeviceOsUnknown ||
		messaging.ParseDeviceOs("xyz") != messaging.DeviceOsUnknown {
		t.Fatal("unexpected ParseDeviceOs results")
	}

	// 2. 跨天边界（UTC 15:59 vs UTC 16:01 在 Asia/Shanghai 下分属两天）
	shanghai := (conf.Analytics{Timezone: "Asia/Shanghai"}).Location()
	w1 := workerhandlers.ComputeSourceEventDayWindow(time.Date(2026, 12, 18, 15, 59, 0, 0, time.UTC), shanghai)
	w2 := workerhandlers.ComputeSourceEventDayWindow(time.Date(2026, 12, 18, 16, 1, 0, 0, time.UTC), shanghai)
	if w1.StatDate.Format("2006-01-02") != "2026-12-18" || w2.StatDate.Format("2006-01-02") != "2026-12-19" {
		t.Fatalf("expected Shanghai midnight split, got w1=%s w2=%s", w1.StatDate.Format("2006-01-02"), w2.StatDate.Format("2006-01-02"))
	}

	// 3. 渠道归一规则
	id, ok := workerhandlers.ResolveSourceIDFromMap(map[string]int{"default": 1, "baidu": 2}, "unknown_ch")
	if !ok || id != 1 {
		t.Fatalf("expected unknown channel fallback to default id=1, got id=%d ok=%v", id, ok)
	}

	// 4. 老消息无 os 字段时默认归一为 0
	store := &stubSourceEventStore{}
	handler := workerhandlers.NewSourceEventReportedHandler(store, shanghai, nil)
	rawPayload, _ := json.Marshal(messaging.ProductSourceEventPayload{
		Source:     "unknown_channel",
		EventType:  messaging.SourceEventOrder,
		DeviceCode: "dev-abc",
	})
	err := handler.Handle(context.Background(), messaging.Event{
		ID:         "msg-src-1",
		Type:       messaging.EventProductSourceEventReported,
		Version:    1,
		OccurredAt: time.Date(2026, 12, 18, 16, 5, 0, 0, time.UTC),
		ProductID:  3,
		Payload:    rawPayload,
	})
	if err != nil {
		t.Fatalf("expected handler success, got %v", err)
	}
	if len(store.inputs) != 1 || store.inputs[0].Os != 0 || store.inputs[0].StatDate.Format("2006-01-02") != "2026-12-19" {
		t.Fatalf("unexpected recorded input: %+v", store.inputs)
	}

	// 5. 拓扑按领域别名与完整工作队列名解析
	topo := messaging.BuildTopology(conf.RabbitMQ{Prefix: "project"})
	if len(topo.AllQueues()) != 4 {
		t.Fatalf("expected 4 registered queues, got %d", len(topo.AllQueues()))
	}
	if spec, ok := topo.QueueByName("sms"); !ok || spec.WorkQueue != "project.sms.worker" {
		t.Fatalf("expected sms queue lookup, got %+v ok=%v", spec, ok)
	}
	if spec, ok := topo.QueueByName("email"); !ok || spec.WorkQueue != "project.email.worker" {
		t.Fatalf("expected email queue lookup, got %+v ok=%v", spec, ok)
	}
	if spec, ok := topo.QueueByName("product"); !ok || spec.WorkQueue != "project.product.worker" {
		t.Fatalf("expected product queue lookup, got %+v ok=%v", spec, ok)
	}
	if spec, ok := topo.QueueByName("project.platform.worker"); !ok || spec.Domain != messaging.DomainPlatform {
		t.Fatalf("expected platform queue by full name, got %+v ok=%v", spec, ok)
	}
}
