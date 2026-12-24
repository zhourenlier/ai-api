package unit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/auth"
	"project.com/pkg/observability"
	adminv1 "project.com/services/admin/api/v1"
	adminmodel "project.com/services/admin/model"
	"project.com/services/common"
)

type stubAuthStateLoader struct {
	state        common.UserAuthState
	found        bool
	loadErr      error
	reloadState  common.UserAuthState
	reloadFound  bool
	reloadErr    error
	useReload    bool
	reloadCalled int
	revokeReason int
}

func (s *stubAuthStateLoader) LoadAuthState(_ context.Context, _, _ int) (common.UserAuthState, bool, error) {
	if s.loadErr != nil {
		return common.UserAuthState{}, false, s.loadErr
	}
	return s.state, s.found, nil
}

func (s *stubAuthStateLoader) ReloadAuthState(_ context.Context, _, _ int) (common.UserAuthState, bool, error) {
	s.reloadCalled++
	if s.reloadErr != nil {
		return common.UserAuthState{}, false, s.reloadErr
	}
	if s.useReload {
		return s.reloadState, s.reloadFound, nil
	}
	return s.state, s.found, nil
}

func (s *stubAuthStateLoader) LoadRevokeReason(_ context.Context, _ int, _ string) (int, error) {
	return s.revokeReason, nil
}

func TestUserRulesAndMasking(t *testing.T) {
	if _, msg := sharedmodel.ValidateUsername("~c12"); msg == "" {
		t.Fatal("expected cancelled username pattern to be rejected for new registration")
	}
	if got, msg := sharedmodel.ValidateUsername("alice_01"); msg != "" || got != "alice_01" {
		t.Fatalf("unexpected valid username result: got=%q msg=%q", got, msg)
	}
	if sharedmodel.CancelledUsername(88) != "~c88" {
		t.Fatalf("unexpected cancelled username: %s", sharedmodel.CancelledUsername(88))
	}
	rawPhone := "13800138000"
	if masked := sharedmodel.MaskPhone(&rawPhone); masked == nil || *masked != "138****8000" {
		t.Fatalf("unexpected masked phone: %v", masked)
	}
	rawEmail := "Alice.Test@Example.COM"
	email, msg := sharedmodel.ValidateOptionalEmail(&rawEmail)
	if msg != "" || email == nil || *email != "alice.test@example.com" {
		t.Fatalf("expected lowercased email, got=%v msg=%q", email, msg)
	}
	if masked := sharedmodel.MaskEmail(email); masked == nil || *masked != "al***@example.com" {
		t.Fatalf("unexpected masked email: %v", masked)
	}
	if errMsg := sharedmodel.ValidateAuthSetting(sharedmodel.AuthSetting{MaxDevices: 0}); errMsg == "" {
		t.Fatal("expected max_devices=0 to fail validation")
	}
	if errMsg := sharedmodel.ValidateAuthSetting(sharedmodel.AuthSetting{MaxDevices: 3}); errMsg != "" {
		t.Fatalf("expected max_devices=3 to pass, got %q", errMsg)
	}
}

func TestRefreshTokenFormatAndParse(t *testing.T) {
	raw, hash, err := auth.GenerateRefreshToken("550e8400-e29b-41d4-a716-446655440000")
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}
	sid, parsedHash, ok := auth.ParseRefreshToken(raw)
	if !ok || sid != "550e8400-e29b-41d4-a716-446655440000" || parsedHash != hash {
		t.Fatalf("ParseRefreshToken mismatch: ok=%v sid=%q hashEqual=%v", ok, sid, parsedHash == hash)
	}
	if _, _, ok := auth.ParseRefreshToken("malformed-token"); ok {
		t.Fatal("expected malformed refresh token to be rejected")
	}
}

func TestUserAuthMiddlewareTokenStates(t *testing.T) {
	gin.SetMode(gin.TestMode)
	verifier := auth.New(&conf.Configs{
		JwtAuth: conf.JwtAuth{Key: "unit-test-secret-key-at-least-32-chars", ExpireTimeout: time.Hour},
	})
	future := time.Now().Add(5 * time.Minute)
	past := time.Now().Add(-1 * time.Minute)
	loader := &stubAuthStateLoader{
		found: true,
		state: common.UserAuthState{
			Status: sharedmodel.UserStatusEnabled,
			Sessions: map[string]common.UserSessionAuthState{
				"sid-active": {Gen: 2, PrevValidUntil: &future},
				"sid-stale":  {Gen: 2, PrevValidUntil: &past},
			},
		},
		revokeReason: sharedmodel.SessionRevokeReasonKicked,
	}
	mw := common.NewOptionalUserAuthMiddleware(verifier, nil, observability.NewMetrics()).SetStateLoader(loader)
	router := gin.New()
	router.GET("/me", mw.Handler(), common.RequireUserAuth(), func(ctx *gin.Context) {
		ctx.JSON(http.StatusOK, gin.H{"ok": true})
	})

	// 1. 当前代 Token -> 200
	tokGen2, _, _ := verifier.IssueUser(auth.UserTokenInput{UserID: 1, ProductID: 1, SessionID: "sid-active", TokenGen: 2, DeviceCode: "d1", TTL: time.Hour})
	assertHTTPCode(t, router, tokGen2, http.StatusOK, "")

	// 2. 宽限期内的上一代 Token -> 200
	tokGen1Grace, _, _ := verifier.IssueUser(auth.UserTokenInput{UserID: 1, ProductID: 1, SessionID: "sid-active", TokenGen: 1, DeviceCode: "d1", TTL: time.Hour})
	assertHTTPCode(t, router, tokGen1Grace, http.StatusOK, "")

	// 3. 超过宽限期的上一代 Token -> 401 TOKEN_REVOKED
	tokGen1Stale, _, _ := verifier.IssueUser(auth.UserTokenInput{UserID: 1, ProductID: 1, SessionID: "sid-stale", TokenGen: 1, DeviceCode: "d1", TTL: time.Hour})
	assertHTTPCode(t, router, tokGen1Stale, http.StatusUnauthorized, "TOKEN_REVOKED")

	// 4. 被挤下线的会话 -> 401 TOKEN_KICKED
	tokKicked, _, _ := verifier.IssueUser(auth.UserTokenInput{UserID: 1, ProductID: 1, SessionID: "sid-kicked", TokenGen: 1, DeviceCode: "d1", TTL: time.Hour})
	assertHTTPCode(t, router, tokKicked, http.StatusUnauthorized, "TOKEN_KICKED")

	// 5. 已过期的 Access JWT -> 401 TOKEN_EXPIRED
	expiredClaims := auth.UserClaims{
		UserID:     1,
		ProductID:  1,
		SessionID:  "sid-active",
		TokenGen:   2,
		DeviceCode: "d1",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "api",
			Subject:   "1",
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
		},
	}
	tokExpired, err := jwt.NewWithClaims(jwt.SigningMethodHS256, expiredClaims).SignedString([]byte("unit-test-secret-key-at-least-32-chars"))
	if err != nil {
		t.Fatalf("issue expired token failed: %v", err)
	}
	if _, parseErr := verifier.ParseUser(tokExpired); !errors.Is(parseErr, auth.ErrTokenExpired) {
		t.Fatalf("expected ErrTokenExpired, got %v", parseErr)
	}
	assertHTTPCode(t, router, tokExpired, http.StatusUnauthorized, "TOKEN_EXPIRED")

	// 6. 基础设施异常（如产品库不可用）-> 503 AUTH_STATE_UNAVAILABLE（严禁伪装成 401 踢出用户）
	loader.loadErr = errors.New("db connection refused")
	assertHTTPCode(t, router, tokGen2, http.StatusServiceUnavailable, "AUTH_STATE_UNAVAILABLE")
	loader.loadErr = nil

	// 7. 缓存回填竞态：缓存仍为 gen=2，但客户端持有刷新后的 gen=3 -> 触发 ReloadAuthState 直查库后放行 200
	loader.useReload = true
	loader.reloadFound = true
	loader.reloadCalled = 0
	loader.reloadState = common.UserAuthState{
		Status: sharedmodel.UserStatusEnabled,
		Sessions: map[string]common.UserSessionAuthState{
			"sid-active": {Gen: 3, PrevValidUntil: &future},
			"sid-new":    {Gen: 1},
		},
	}
	tokGen3, _, _ := verifier.IssueUser(auth.UserTokenInput{UserID: 1, ProductID: 1, SessionID: "sid-active", TokenGen: 3, DeviceCode: "d1", TTL: time.Hour})
	assertHTTPCode(t, router, tokGen3, http.StatusOK, "")
	if loader.reloadCalled != 1 {
		t.Fatalf("expected ReloadAuthState to be called once on newer gen, got %d", loader.reloadCalled)
	}

	// 8. 缓存回填竞态：新登录的会话 sid-new 不在旧缓存中 -> 触发 ReloadAuthState 查到后放行 200
	tokNewSess, _, _ := verifier.IssueUser(auth.UserTokenInput{UserID: 1, ProductID: 1, SessionID: "sid-new", TokenGen: 1, DeviceCode: "d2", TTL: time.Hour})
	assertHTTPCode(t, router, tokNewSess, http.StatusOK, "")
	if loader.reloadCalled != 2 {
		t.Fatalf("expected ReloadAuthState to be called on missing session, got %d", loader.reloadCalled)
	}

	// 9. ReloadAuthState 自身失败 -> 503 AUTH_STATE_UNAVAILABLE
	loader.reloadErr = errors.New("replica timeout")
	assertHTTPCode(t, router, tokNewSess, http.StatusServiceUnavailable, "AUTH_STATE_UNAVAILABLE")
}

func assertHTTPCode(t *testing.T, router *gin.Engine, token string, wantStatus int, wantCode string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != wantStatus {
		t.Fatalf("status=%d want=%d body=%s", w.Code, wantStatus, w.Body.String())
	}
	if wantCode != "" {
		var resp struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		if resp.Code != wantCode {
			t.Fatalf("code=%q want=%q body=%s", resp.Code, wantCode, w.Body.String())
		}
	}
}

type stubAdminProductUserService struct {
	adminv1.ProductUserService
	lastInput adminmodel.ProductUserUpdateInput
}

func (s *stubAdminProductUserService) Update(_ context.Context, _, _ int, input adminmodel.ProductUserUpdateInput, _ adminmodel.ProductUserActor) (adminmodel.ProductUser, error) {
	s.lastInput = input
	return adminmodel.ProductUser{
		ID:       7,
		Username: "alice",
		Nickname: input.Nickname,
		Phone:    input.Phone,
		Email:    input.Email,
		Remark:   input.Remark,
		Status:   input.Status,
	}, nil
}

func TestAdminProductUserUpdateNullableFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &stubAdminProductUserService{}
	srv := adminv1.NewProductUserServer(stub)
	router := gin.New()
	router.PATCH("/admin/v1/product-users/:id", func(ctx *gin.Context) {
		ctx.Set(common.ProductContextKey, common.ProductContext{ID: 1, Key: "test"})
		ctx.Next()
	}, srv.Update)

	// 1. 显式传入 null -> Set*=true 且指针为 nil（触发解绑/清空）
	reqClear := httptest.NewRequest(http.MethodPatch, "/admin/v1/product-users/7", bytes.NewBufferString(`{"nickname":"Alice","status":1,"phone":null,"email":null,"remark":null}`))
	reqClear.Header.Set("Content-Type", "application/json")
	wClear := httptest.NewRecorder()
	router.ServeHTTP(wClear, reqClear)
	if wClear.Code != http.StatusOK {
		t.Fatalf("expected 200 on null clear, got %d body=%s", wClear.Code, wClear.Body.String())
	}
	if !stub.lastInput.SetPhone || stub.lastInput.Phone != nil {
		t.Fatalf("expected SetPhone=true & Phone=nil, got Set=%v Val=%v", stub.lastInput.SetPhone, stub.lastInput.Phone)
	}
	if !stub.lastInput.SetEmail || stub.lastInput.Email != nil {
		t.Fatalf("expected SetEmail=true & Email=nil, got Set=%v Val=%v", stub.lastInput.SetEmail, stub.lastInput.Email)
	}
	if !stub.lastInput.SetRemark || stub.lastInput.Remark != nil {
		t.Fatalf("expected SetRemark=true & Remark=nil, got Set=%v Val=%v", stub.lastInput.SetRemark, stub.lastInput.Remark)
	}

	// 2. 省略可空字段 -> Set*=false（不改动原值）
	reqOmit := httptest.NewRequest(http.MethodPatch, "/admin/v1/product-users/7", bytes.NewBufferString(`{"nickname":"Alice2","status":1}`))
	reqOmit.Header.Set("Content-Type", "application/json")
	wOmit := httptest.NewRecorder()
	router.ServeHTTP(wOmit, reqOmit)
	if wOmit.Code != http.StatusOK {
		t.Fatalf("expected 200 on omit, got %d body=%s", wOmit.Code, wOmit.Body.String())
	}
	if stub.lastInput.SetPhone || stub.lastInput.SetEmail || stub.lastInput.SetRemark {
		t.Fatalf("expected Set*=false when omitted, got phone=%v email=%v remark=%v", stub.lastInput.SetPhone, stub.lastInput.SetEmail, stub.lastInput.SetRemark)
	}
}
