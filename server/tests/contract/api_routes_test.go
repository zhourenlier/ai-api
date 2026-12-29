package contract

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"project.com/conf"
	"project.com/pkg/auth"
	"project.com/pkg/httpmw"
	"project.com/pkg/internalauth"
	"project.com/pkg/observability"
	clientapi "project.com/services/api/api"
	clientv1 "project.com/services/api/api/v1"
	clientmodel "project.com/services/api/model"
	commonapi "project.com/services/common/api"
	commonv1 "project.com/services/common/api/v1"
	commonmodel "project.com/services/common/model"
)

type stubContractPlanService struct{}

func (stubContractPlanService) ListByType(context.Context, clientmodel.ProductTarget, int) ([]clientmodel.ClientPlan, error) {
	return []clientmodel.ClientPlan{}, nil
}

func (stubContractPlanService) GetByID(context.Context, clientmodel.ProductTarget, int) (clientmodel.ClientPlan, error) {
	return clientmodel.ClientPlan{}, nil
}

type stubContractEventService struct{}

func (stubContractEventService) Report(_ context.Context, _ clientmodel.ProductTarget, input clientmodel.SourceEventReportInput, _ string) (clientmodel.SourceEventReportResult, error) {
	return clientmodel.SourceEventReportResult{
		MessageID:  "msg-contract-01",
		EventType:  input.EventType,
		DeviceCode: input.DeviceCode,
		Accepted:   true,
	}, nil
}

type stubContractUserService struct{}

func (stubContractUserService) Register(context.Context, clientmodel.ProductTarget, clientmodel.UserRegisterInput, string) (clientmodel.User, error) {
	return clientmodel.User{}, nil
}
func (stubContractUserService) Login(context.Context, clientmodel.ProductTarget, clientmodel.UserLoginInput) (clientmodel.UserLoginResult, error) {
	return clientmodel.UserLoginResult{}, nil
}
func (stubContractUserService) LoginByPhone(context.Context, clientmodel.ProductTarget, clientmodel.UserPhoneLoginInput, string) (clientmodel.UserLoginResult, error) {
	return clientmodel.UserLoginResult{}, nil
}
func (stubContractUserService) LoginByEmail(context.Context, clientmodel.ProductTarget, clientmodel.UserEmailLoginInput, string) (clientmodel.UserLoginResult, error) {
	return clientmodel.UserLoginResult{}, nil
}
func (stubContractUserService) RefreshToken(context.Context, clientmodel.ProductTarget, clientmodel.UserRefreshInput) (clientmodel.UserTokenPair, error) {
	return clientmodel.UserTokenPair{}, nil
}
func (stubContractUserService) Logout(context.Context, clientmodel.ProductTarget, int, string) error {
	return nil
}
func (stubContractUserService) Get(_ context.Context, _ clientmodel.ProductTarget, userID int) (clientmodel.User, error) {
	return clientmodel.User{ID: userID, Username: "alice", Nickname: "Alice", Status: 1}, nil
}
func (stubContractUserService) UpdateProfile(context.Context, clientmodel.ProductTarget, int, clientmodel.UserProfileUpdateInput) (clientmodel.User, error) {
	return clientmodel.User{}, nil
}
func (stubContractUserService) BindEmail(context.Context, clientmodel.ProductTarget, int, clientmodel.UserEmailBindInput) (clientmodel.User, error) {
	return clientmodel.User{}, nil
}
func (stubContractUserService) ChangePassword(context.Context, clientmodel.ProductTarget, int, clientmodel.UserPasswordChangeInput) error {
	return nil
}
func (stubContractUserService) CancelSelf(context.Context, clientmodel.ProductTarget, int, clientmodel.UserCancelInput) error {
	return nil
}

type stubContractWebhookService struct{}

func (stubContractWebhookService) HandlePaymentNotify(context.Context, commonmodel.WebhookNotifyRequest) (commonmodel.WebhookNotifyResult, error) {
	return commonmodel.WebhookNotifyResult{HTTPStatus: http.StatusOK, ContentType: "text/plain; charset=utf-8", Body: "success"}, nil
}

func TestAPIRoutesAuthorizationBoundaries(t *testing.T) {
	gin.SetMode(gin.TestMode)
	jwtKey := "contract-test-secret-key-at-least-32-chars"
	sysSecret := "contract-syskey-secret-at-least-32-chars-01"
	verifier := auth.New(&conf.Configs{
		JwtAuth: conf.JwtAuth{Key: jwtKey, ExpireTimeout: time.Hour},
	})
	internalVerifier := internalauth.NewVerifier(internalauth.Config{
		Enabled: true,
		MaxTTL:  5 * time.Minute,
		Clients: []internalauth.ClientConfig{
			{ClientID: "crm", Status: 1, Secrets: []string{sysSecret}, AllowedProducts: []string{"*"}},
		},
	})
	metrics := observability.NewMetrics()
	optionalAuth := httpmw.NewOptionalUserAuthMiddleware(verifier, nil, metrics).SetInternalVerifier(internalVerifier)
	deviceResolver := httpmw.NewDeviceResolverMiddleware()

	engine := gin.New()
	clientapi.RegisterRoutes(engine, httpmw.NewHealth(&conf.Configs{Server: conf.Server{Service: "api"}}), &clientv1.Servers{
		Plan:  clientv1.NewPlanServer(stubContractPlanService{}),
		Event: clientv1.NewEventServer(stubContractEventService{}),
		User:  clientv1.NewUserServer(stubContractUserService{}),
	}, clientapi.RouteMiddlewares{
		ResolveProduct: func(ctx *gin.Context) {
			ctx.Set(httpmw.ProductContextKey, httpmw.ProductContext{ID: 1, Key: "test"})
			ctx.Next()
		},
		InternalOnlyAuth: optionalAuth.InternalOnlyHandler(),
		OptionalUserAuth: optionalAuth.Handler(),
		ResolveDevice:    deviceResolver.Handler(),
		RequireUserAuth:  httpmw.RequireUserAuth(),
	})

	// 1. 公开路由携带损坏/过期 Bearer Token：直接放行且不污染无效 Token 指标
	pubReq := httptest.NewRequest(http.MethodGet, "/api/v1/plans?type=1", nil)
	pubReq.Header.Set("X-Device-Code", "dev-public-01")
	pubReq.Header.Set("Authorization", "Bearer malformed.expired.token")
	pubRec := httptest.NewRecorder()
	engine.ServeHTTP(pubRec, pubReq)
	if pubRec.Code != http.StatusOK {
		t.Fatalf("public route with dirty bearer status = %d body=%s", pubRec.Code, pubRec.Body.String())
	}
	if got := metrics.Snapshot()[string(observability.ClientTokenInvalid)]; got != 0 {
		t.Fatalf("expected ClientTokenInvalid = 0 on public route, got %d", got)
	}

	// 2. 公开路由携带 sysKey 命中登录黑名单：仍由 InternalOnlyAuth 返回 403 INTERNAL_ROUTE_FORBIDDEN
	sysTok, err := internalauth.Sign(internalauth.SignInput{
		ClientID: "crm", Secret: sysSecret, UserID: 9, ProductKey: "test", TTL: time.Minute,
	})
	if err != nil {
		t.Fatalf("sign sysKey failed: %v", err)
	}
	sysReq := httptest.NewRequest(http.MethodPost, "/api/v1/users/login", bytes.NewBufferString(`{"username":"a","password":"b"}`))
	sysReq.Header.Set("Content-Type", "application/json")
	sysReq.Header.Set("X-Device-Code", "dev-public-01")
	sysReq.Header.Set("Authorization", "sysKey "+sysTok)
	sysRec := httptest.NewRecorder()
	engine.ServeHTTP(sysRec, sysReq)
	if sysRec.Code != http.StatusForbidden || !strings.Contains(sysRec.Body.String(), "INTERNAL_ROUTE_FORBIDDEN") {
		t.Fatalf("expected 403 INTERNAL_ROUTE_FORBIDDEN, got %d body=%s", sysRec.Code, sysRec.Body.String())
	}

	// 3. 可选授权路由：匿名用 Header 设备码；携带有效 Token 时由 Token 设备码覆盖
	anonReq := httptest.NewRequest(http.MethodPost, "/api/v1/events/report", bytes.NewBufferString(`{"source":"default","eventType":1}`))
	anonReq.Header.Set("Content-Type", "application/json")
	anonReq.Header.Set("X-Device-Code", "dev-anon-01")
	anonRec := httptest.NewRecorder()
	engine.ServeHTTP(anonRec, anonReq)
	if anonRec.Code != http.StatusAccepted || !strings.Contains(anonRec.Body.String(), `"deviceCode":"dev-anon-01"`) {
		t.Fatalf("optional route anon failed: status=%d body=%s", anonRec.Code, anonRec.Body.String())
	}

	validUserTok, _, err := verifier.IssueUser(auth.UserTokenInput{
		UserID: 7, ProductID: 1, SessionID: "sid-1", TokenGen: 1, DeviceCode: "dev-token-bound", TTL: time.Hour,
	})
	if err != nil {
		t.Fatalf("issue user token failed: %v", err)
	}
	authedOptReq := httptest.NewRequest(http.MethodPost, "/api/v1/events/report", bytes.NewBufferString(`{"source":"default","eventType":1}`))
	authedOptReq.Header.Set("Content-Type", "application/json")
	authedOptReq.Header.Set("X-Device-Code", "dev-header-ignored")
	authedOptReq.Header.Set("Authorization", "Bearer "+validUserTok)
	authedOptRec := httptest.NewRecorder()
	engine.ServeHTTP(authedOptRec, authedOptReq)
	if authedOptRec.Code != http.StatusAccepted || !strings.Contains(authedOptRec.Body.String(), `"deviceCode":"dev-token-bound"`) {
		t.Fatalf("optional route authed override failed: status=%d body=%s", authedOptRec.Code, authedOptRec.Body.String())
	}

	// 4. 必须授权路由：未带 Token 返回 401 UNAUTHORIZED；过期 Token 返回 401 TOKEN_EXPIRED；有效 Token 返回 200
	unauthReq := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	unauthRec := httptest.NewRecorder()
	engine.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized || !strings.Contains(unauthRec.Body.String(), "UNAUTHORIZED") {
		t.Fatalf("required route without token expected 401 UNAUTHORIZED, got %d body=%s", unauthRec.Code, unauthRec.Body.String())
	}

	expiredClaims := auth.UserClaims{
		UserID: 7, ProductID: 1, SessionID: "sid-1", TokenGen: 1, DeviceCode: "dev-token-bound",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "api",
			Subject:   "7",
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-1 * time.Hour)),
		},
	}
	expiredTok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, expiredClaims).SignedString([]byte(jwtKey))
	if err != nil {
		t.Fatalf("sign expired token failed: %v", err)
	}
	expiredReq := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	expiredReq.Header.Set("Authorization", "Bearer "+expiredTok)
	expiredRec := httptest.NewRecorder()
	engine.ServeHTTP(expiredRec, expiredReq)
	if expiredRec.Code != http.StatusUnauthorized || !strings.Contains(expiredRec.Body.String(), "TOKEN_EXPIRED") {
		t.Fatalf("required route with expired token expected 401 TOKEN_EXPIRED, got %d body=%s", expiredRec.Code, expiredRec.Body.String())
	}

	okReq := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	okReq.Header.Set("Authorization", "Bearer "+validUserTok)
	okRec := httptest.NewRecorder()
	engine.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK || !strings.Contains(okRec.Body.String(), `"username":"alice"`) {
		t.Fatalf("required route with valid token expected 200, got %d body=%s", okRec.Code, okRec.Body.String())
	}
}

func TestCommonRoutesRegistrationBoundaries(t *testing.T) {
	gin.SetMode(gin.TestMode)
	checkoutPage, err := commonv1.NewCheckoutPageHandler(&conf.Configs{})
	if err != nil {
		t.Fatalf("NewCheckoutPageHandler failed: %v", err)
	}
	engine := gin.New()
	commonapi.RegisterRoutes(engine, httpmw.NewHealth(&conf.Configs{Server: conf.Server{Service: "common"}}), commonv1.NewServers(
		checkoutPage,
		commonv1.NewWebhookHandler(stubContractWebhookService{}),
		commonv1.NewOAuthCallbackHandler(nil),
	))

	healthRec := httptest.NewRecorder()
	engine.ServeHTTP(healthRec, httptest.NewRequest(http.MethodGet, "/common/v1/health", nil))
	if healthRec.Code != http.StatusOK {
		t.Fatalf("common health status = %d", healthRec.Code)
	}

	pageRec := httptest.NewRecorder()
	engine.ServeHTTP(pageRec, httptest.NewRequest(http.MethodGet, "/pay/test/ORD20261229", nil))
	if pageRec.Code != http.StatusOK || !strings.Contains(pageRec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("common checkout page status=%d content-type=%q", pageRec.Code, pageRec.Header().Get("Content-Type"))
	}

	oauthRec := httptest.NewRecorder()
	engine.ServeHTTP(oauthRec, httptest.NewRequest(http.MethodGet, "/oauth/wechat/callback?code=abc", nil))
	if oauthRec.Code != http.StatusOK {
		t.Fatalf("common oauth bridge status = %d body=%s", oauthRec.Code, oauthRec.Body.String())
	}

	webhookRec := httptest.NewRecorder()
	engine.ServeHTTP(webhookRec, httptest.NewRequest(http.MethodPost, "/webhooks/alipay/notify/acc_01", bytes.NewBufferString("raw")))
	if webhookRec.Code != http.StatusOK || webhookRec.Body.String() != "success" {
		t.Fatalf("common webhook status=%d body=%q", webhookRec.Code, webhookRec.Body.String())
	}
}
