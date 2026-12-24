package unit

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/auth"
	"project.com/pkg/internalauth"
	"project.com/pkg/observability"
	"project.com/services/common"
)

func TestInternalAuthVerifierRules(t *testing.T) {
	secA := "crm-primary-secret-at-least-32-bytes-001"
	secB := "crm-rotated-secret-at-least-32-bytes-002"
	verifier := internalauth.NewVerifier(internalauth.Config{
		Enabled:      true,
		MaxTTL:       5 * time.Minute,
		ClockSkew:    30 * time.Second,
		DeniedRoutes: []string{"DELETE /api/v1/wallet/*"},
		Clients: []internalauth.ClientConfig{
			{
				ClientID:        "crm",
				Status:          1,
				Secrets:         []string{secA, secB},
				AllowedProducts: []string{"test"},
				IPWhitelist:     []string{"10.0.0.0/24", "127.0.0.1"},
				EncryptRequired: false,
			},
			{
				ClientID:        "disabled_sys",
				Status:          0,
				Secrets:         []string{secA},
				AllowedProducts: []string{"*"},
			},
		},
	})

	now := time.Now()
	tok, err := internalauth.Sign(internalauth.SignInput{
		ClientID:   "crm",
		Secret:     secB,
		UserID:     42,
		ProductKey: "test",
		TTL:        2 * time.Minute,
		Now:        now,
	})
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}

	// 1. 合法轮换密钥 + 白名单 IP + 合法产品 -> 通过并填充默认设备码
	res, err := verifier.Verify(internalauth.VerifyRequest{
		Token: tok, ClientIP: "10.0.0.88", Method: "GET", Route: "/api/v1/users/me", ProductKey: "test", Now: now,
	})
	if err != nil {
		t.Fatalf("expected valid sysKey, got err=%v", err)
	}
	if res.UserID != 42 || res.ClientID != "crm" || res.DeviceCode != "internal:crm" {
		t.Fatalf("unexpected verified result: %+v", res)
	}

	// 2. 内置禁止路由与配置追加禁止路由均拦截
	if _, err := verifier.Verify(internalauth.VerifyRequest{
		Token: tok, ClientIP: "127.0.0.1", Method: "POST", Route: "/api/v1/users/login", ProductKey: "test", Now: now,
	}); !errors.Is(err, internalauth.ErrRouteForbidden) {
		t.Fatalf("expected ErrRouteForbidden for login, got %v", err)
	}
	if _, err := verifier.Verify(internalauth.VerifyRequest{
		Token: tok, ClientIP: "127.0.0.1", Method: "DELETE", Route: "/api/v1/wallet/123", ProductKey: "test", Now: now,
	}); !errors.Is(err, internalauth.ErrRouteForbidden) {
		t.Fatalf("expected ErrRouteForbidden for config denied route, got %v", err)
	}

	// 3. 来源 IP 不在白名单
	if _, err := verifier.Verify(internalauth.VerifyRequest{
		Token: tok, ClientIP: "192.168.1.9", Method: "GET", Route: "/api/v1/users/me", ProductKey: "test", Now: now,
	}); !errors.Is(err, internalauth.ErrIPForbidden) {
		t.Fatalf("expected ErrIPForbidden, got %v", err)
	}

	// 4. 产品不一致或未授权
	if _, err := verifier.Verify(internalauth.VerifyRequest{
		Token: tok, ClientIP: "127.0.0.1", Method: "GET", Route: "/api/v1/users/me", ProductKey: "other_prod", Now: now,
	}); !errors.Is(err, internalauth.ErrProductForbidden) {
		t.Fatalf("expected ErrProductForbidden, got %v", err)
	}

	// 5. 有效期超过 max_ttl -> ErrTokenExpired
	longTok, _ := internalauth.Sign(internalauth.SignInput{
		ClientID: "crm", Secret: secA, UserID: 42, ProductKey: "test", TTL: 10 * time.Minute, Now: now,
	})
	if _, err := verifier.Verify(internalauth.VerifyRequest{
		Token: longTok, ClientIP: "127.0.0.1", Method: "GET", Route: "/api/v1/users/me", ProductKey: "test", Now: now,
	}); !errors.Is(err, internalauth.ErrTokenExpired) {
		t.Fatalf("expected ErrTokenExpired for overlong ttl, got %v", err)
	}

	// 6. 停用子系统 -> ErrClientDisabled
	disTok, _ := internalauth.Sign(internalauth.SignInput{
		ClientID: "disabled_sys", Secret: secA, UserID: 42, ProductKey: "test", TTL: time.Minute, Now: now,
	})
	if _, err := verifier.Verify(internalauth.VerifyRequest{
		Token: disTok, ClientIP: "127.0.0.1", Method: "GET", Route: "/api/v1/users/me", ProductKey: "test", Now: now,
	}); !errors.Is(err, internalauth.ErrClientDisabled) {
		t.Fatalf("expected ErrClientDisabled, got %v", err)
	}
}

func TestOptionalUserAuthSysKeyMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sec := "internal-mw-secret-at-least-32-bytes-001"
	jwtVerifier := auth.New(&conf.Configs{
		JwtAuth: conf.JwtAuth{Key: "unit-test-secret-key-at-least-32-chars", ExpireTimeout: time.Hour},
	})
	intVerifier := internalauth.NewVerifier(internalauth.Config{
		Enabled: true,
		MaxTTL:  5 * time.Minute,
		Clients: []internalauth.ClientConfig{
			{ClientID: "crm", Status: 1, Secrets: []string{sec}, AllowedProducts: []string{"*"}},
		},
	})
	loader := &stubAuthStateLoader{
		found: true,
		state: common.UserAuthState{Status: sharedmodel.UserStatusEnabled, Sessions: map[string]common.UserSessionAuthState{}},
	}
	mw := common.NewOptionalUserAuthMiddleware(jwtVerifier, nil, observability.NewMetrics()).
		SetStateLoader(loader).
		SetInternalVerifier(intVerifier)

	router := gin.New()
	router.Use(func(ctx *gin.Context) {
		ctx.Set(common.ProductContextKey, common.ProductContext{ID: 1, Key: "test"})
		ctx.Next()
	})
	router.Use(mw.Handler())
	router.GET("/api/v1/users/me", common.RequireUserAuth(), func(ctx *gin.Context) {
		p, _ := common.GetUserPrincipal(ctx)
		ctx.JSON(http.StatusOK, gin.H{"uid": p.UserID, "internal": p.Internal, "clientId": p.ClientID, "skipCrypto": p.SkipCrypto})
	})
	router.POST("/api/v1/users/me/cancel", common.RequireUserAuth(), func(ctx *gin.Context) {
		ctx.JSON(http.StatusOK, gin.H{"ok": true})
	})

	tok, _ := internalauth.Sign(internalauth.SignInput{ClientID: "crm", Secret: sec, UserID: 77, ProductKey: "test", TTL: time.Minute})

	// 1. 合法 sysKey 无在线会话依然放行 200
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	req.Header.Set("Authorization", "sysKey "+tok)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	var payload struct {
		UID        int    `json:"uid"`
		Internal   bool   `json:"internal"`
		ClientID   string `json:"clientId"`
		SkipCrypto bool   `json:"skipCrypto"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &payload)
	if payload.UID != 77 || !payload.Internal || payload.ClientID != "crm" || !payload.SkipCrypto {
		t.Fatalf("unexpected principal payload: %+v", payload)
	}

	// 2. 命中禁止路由 -> 403 INTERNAL_ROUTE_FORBIDDEN
	reqBan := httptest.NewRequest(http.MethodPost, "/api/v1/users/me/cancel", nil)
	reqBan.Header.Set("Authorization", "sysKey "+tok)
	wBan := httptest.NewRecorder()
	router.ServeHTTP(wBan, reqBan)
	if wBan.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on banned route, got %d body=%s", wBan.Code, wBan.Body.String())
	}

	// 3. 目标用户停用 -> 401 INTERNAL_USER_INVALID
	loader.state.Status = sharedmodel.UserStatusDisabled
	reqDis := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	reqDis.Header.Set("Authorization", "sysKey "+tok)
	wDis := httptest.NewRecorder()
	router.ServeHTTP(wDis, reqDis)
	if wDis.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on disabled user, got %d body=%s", wDis.Code, wDis.Body.String())
	}

	// 4. 产品库不可用 -> 503 AUTH_STATE_UNAVAILABLE
	loader.loadErr = errors.New("db down")
	reqDown := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	reqDown.Header.Set("Authorization", "sysKey "+tok)
	wDown := httptest.NewRecorder()
	router.ServeHTTP(wDown, reqDown)
	if wDown.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on db down, got %d body=%s", wDown.Code, wDown.Body.String())
	}
}
