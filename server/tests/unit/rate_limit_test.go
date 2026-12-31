package unit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	"project.com/pkg/cryptox"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpmw/batch"
	"project.com/pkg/httpx"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	adminhttpkit "project.com/services/admin/api/v1/httpkit"
	adminmodel "project.com/services/admin/model"
	apiv1 "project.com/services/api/api/v1"
	apimodel "project.com/services/api/model"
)

func TestRateLimitLuaIsRedis5Compatible(t *testing.T) {
	raw, err := os.ReadFile("../../pkg/redisx/ratelimit.go")
	if err != nil {
		t.Fatalf("read ratelimit.go: %v", err)
	}
	src := string(raw)
	marker := "const rateLimitLua = `"
	start := strings.Index(src, marker)
	if start < 0 {
		t.Fatalf("rateLimitLua constant not found")
	}
	rest := src[start+len(marker):]
	end := strings.Index(rest, "`")
	if end < 0 {
		t.Fatalf("rateLimitLua closing backtick not found")
	}
	luaBody := rest[:end]
	for _, forbidden := range []string{"KEEPTTL", "GETDEL", "GETEX", "redis.call('TIME'"} {
		if strings.Contains(luaBody, forbidden) {
			t.Fatalf("rateLimitLua contains disallowed Redis 6+/non-deterministic command %q", forbidden)
		}
	}
}

func TestRateLimitKeyDigestsPII(t *testing.T) {
	phone := "13800138000"
	key := rediskeys.RateLimit("sms_send", "phone", "1:"+phone)
	if strings.Contains(key, phone) {
		t.Fatalf("rate limit key must not expose raw phone: %q", key)
	}
	if !strings.HasPrefix(key, "rl:sms_send:phone:") {
		t.Fatalf("unexpected rate limit key format: %q", key)
	}

	email := "alice@example.com"
	emailKey := rediskeys.RateLimit("email_send", "email", "1:"+email)
	if strings.Contains(emailKey, email) {
		t.Fatalf("rate limit key must not expose raw email: %q", emailKey)
	}
}

func TestRateLimiterLocalFallbackBoundedLRUAndBurst(t *testing.T) {
	cfg := &conf.Configs{}
	cfg.RateLimit.LocalShardLimit = 4 // 16 * 4 = 64 max buckets
	cfg.RateLimit.LocalFallbackRatio = 1.0
	metrics := observability.NewMetrics()
	client := &redisx.Client{}
	limiter := redisx.NewRateLimiter(client, cfg, metrics, nil)

	rule := redisx.RateRule{Scope: "captcha_create", Limit: 10, Window: time.Minute, Burst: 2}
	for i := 0; i < 2; i++ {
		d, err := limiter.Allow(context.Background(), rule, "ip", "10.0.0.1")
		if err != nil || !d.Allowed || !d.Degraded {
			t.Fatalf("attempt %d expected allowed+degraded, got %+v err=%v", i, d, err)
		}
	}
	blocked, err := limiter.Allow(context.Background(), rule, "ip", "10.0.0.1")
	if err != nil || blocked.Allowed || blocked.RetryAfterSeconds() < 1 {
		t.Fatalf("3rd attempt expected blocked with Retry-After >= 1, got %+v err=%v", blocked, err)
	}
	snap := metrics.Snapshot()
	if snap[string(observability.RateLimitRedisFallback)] != 3 {
		t.Fatalf("expected 3 redis fallback metrics, got %d", snap[string(observability.RateLimitRedisFallback)])
	}

	// Concurrent flood of distinct IPs must stay bounded and race-free.
	var wg sync.WaitGroup
	for i := 0; i < 500; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, _ = limiter.Allow(context.Background(), rule, "ip", fmt.Sprintf("192.0.2.%d", idx))
		}(i)
	}
	wg.Wait()
}

func TestRateLimitMiddlewareSysKeyDryRunAndCryptoOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	enabled := true
	cfg := &conf.Configs{
		RateLimit: conf.RateLimit{
			Enabled: &enabled,
			SysKeyDefault: conf.RateLimitBucket{
				Limit:  60,
				Window: time.Minute,
				Burst:  10,
			},
			Rules: []conf.RateLimitRule{
				{
					Method:  "POST",
					Path:    "/api/v1/users/login",
					Scope:   "user_login",
					Enabled: &enabled,
					Dimensions: map[string]conf.RateLimitBucket{
						"ip": {Limit: 2, Window: time.Minute, Burst: 1},
					},
					SysKey: &conf.RateLimitBucket{Limit: 100, Window: time.Minute, Burst: 5},
				},
			},
		},
	}
	metrics := observability.NewMetrics()
	limiter := redisx.NewRateLimiter(&redisx.Client{}, cfg, metrics, nil)
	rlMW := httpmw.NewRateLimitMiddleware(cfg, limiter, metrics, nil)
	cryptoMW := httpmw.NewCryptoTransportMiddleware(conf.CryptoModeRequired, &cryptox.Cipher{})

	engine := gin.New()
	engine.Use(httpmw.NewMiddleware(cfg, nil).Common()...)
	engine.POST("/api/v1/users/login", func(ctx *gin.Context) {
		if ctx.GetHeader("X-Test-SysKey") == "1" {
			ctx.Set(httpmw.UserPrincipalContextKey, httpmw.UserPrincipal{
				UserID:     1,
				Internal:   true,
				ClientID:   "internal-billing",
				SkipCrypto: true,
			})
		}
		ctx.Next()
	}, rlMW.Handler(), cryptoMW.Handler(), func(ctx *gin.Context) {
		httpx.Success(ctx, gin.H{"ok": true}, "ok")
	})

	// 1st public request passes rate limit and hits CryptoTransport (400 ENCRYPTION_REQUIRED).
	w1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/users/login", strings.NewReader("{}"))
	req1.Header.Set("Origin", "http://example.com")
	req1.RemoteAddr = "203.0.113.10:12345"
	engine.ServeHTTP(w1, req1)
	if w1.Code != http.StatusBadRequest {
		t.Fatalf("expected 1st request to reach crypto middleware (400), got %d", w1.Code)
	}

	// 2nd public request is short-circuited with 429 before CryptoTransport.
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/users/login", strings.NewReader("{bad-ciphertext"))
	req2.RemoteAddr = "203.0.113.10:12345"
	engine.ServeHTTP(w2, req2)
	if w2.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 2nd request blocked with 429 before crypto, got %d body=%s", w2.Code, w2.Body.String())
	}
	if w2.Header().Get("Retry-After") == "" {
		t.Fatalf("expected Retry-After header on 429 response")
	}

	// sysKey from the same IP uses its isolated bucket and passes through.
	w3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/users/login", strings.NewReader("{}"))
	req3.RemoteAddr = "203.0.113.10:12345"
	req3.Header.Set("X-Test-SysKey", "1")
	engine.ServeHTTP(w3, req3)
	if w3.Code != http.StatusOK {
		t.Fatalf("expected sysKey request to succeed (200), got %d body=%s", w3.Code, w3.Body.String())
	}

	// Verify CORS exposes Retry-After when origin is allowed.
	cfg.Other.AllowOrigins = []string{"https://app.example.com"}
	corsEngine := gin.New()
	corsEngine.Use(httpmw.NewMiddleware(cfg, nil).Common()...)
	corsEngine.GET("/ping", func(ctx *gin.Context) { httpx.Success(ctx, nil, "ok") })
	wCORS := httptest.NewRecorder()
	reqCORS := httptest.NewRequest(http.MethodGet, "/ping", nil)
	reqCORS.Header.Set("Origin", "https://app.example.com")
	corsEngine.ServeHTTP(wCORS, reqCORS)
	if expose := wCORS.Header().Get("Access-Control-Expose-Headers"); !strings.Contains(expose, "Retry-After") {
		t.Fatalf("expected Access-Control-Expose-Headers to contain Retry-After, got %q", expose)
	}

	// Verify dry-run records would-block metric without rejecting.
	dryCfg := *cfg
	dryCfg.RateLimit.DryRun = true
	dryMW := httpmw.NewRateLimitMiddleware(&dryCfg, limiter, metrics, nil)
	dryEngine := gin.New()
	dryEngine.POST("/api/v1/users/login", dryMW.Handler(), func(ctx *gin.Context) {
		httpx.Success(ctx, nil, "ok")
	})
	wDry := httptest.NewRecorder()
	reqDry := httptest.NewRequest(http.MethodPost, "/api/v1/users/login", nil)
	reqDry.RemoteAddr = "203.0.113.10:12345"
	dryEngine.ServeHTTP(wDry, reqDry)
	if wDry.Code != http.StatusOK {
		t.Fatalf("expected dry-run request to pass (200), got %d", wDry.Code)
	}
	if metrics.Snapshot()[string(observability.RateLimitDryRunWouldBlock)] < 1 {
		t.Fatalf("expected dry-run would-block metric >= 1")
	}
}

func TestBatchQueryDoesNotBypassSubRouteRateLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	enabled := true
	cfg := &conf.Configs{
		RateLimit: conf.RateLimit{
			Enabled: &enabled,
			Rules: []conf.RateLimitRule{
				{
					Method:  "GET",
					Path:    "/api/v1/items",
					Scope:   "items_list",
					Enabled: &enabled,
					Dimensions: map[string]conf.RateLimitBucket{
						"ip": {Limit: 1, Window: time.Minute, Burst: 1},
					},
				},
			},
		},
	}
	limiter := redisx.NewRateLimiter(&redisx.Client{}, cfg, observability.NewMetrics(), nil)
	rlMW := httpmw.NewRateLimitMiddleware(cfg, limiter, observability.NewMetrics(), nil)

	engine := gin.New()
	engine.GET("/api/v1/items", rlMW.Handler(), func(ctx *gin.Context) {
		httpx.Success(ctx, gin.H{"items": []string{}}, "ok")
	})
	engine.POST("/api/v1/batch/query", batch.NewExecutor(engine, batch.Config{
		AllowedPrefix:  "/api/v1/",
		ForbiddenPaths: []string{"/api/v1/batch/query"},
		MaxConcurrency: 1,
	}).Handler())

	body := `{"requests":[{"key":"first","path":"/api/v1/items"},{"key":"second","path":"/api/v1/items"}]}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/batch/query", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "198.51.100.7:9999"
	engine.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected outer batch 200, got %d body=%s", w.Code, w.Body.String())
	}
	var env struct {
		Data batch.QueryResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal batch response: %v", err)
	}
	s1 := env.Data.Results["first"].Status
	s2 := env.Data.Results["second"].Status
	if !((s1 == 200 && s2 == 429) || (s1 == 429 && s2 == 200)) {
		t.Fatalf("expected exactly one 200 and one 429 in batch results, got first=%d second=%d", s1, s2)
	}
}

func TestRateLimitDomainErrorWritesRetryAfter(t *testing.T) {
	gin.SetMode(gin.TestMode)

	wAPI := httptest.NewRecorder()
	ctxAPI, _ := gin.CreateTestContext(wAPI)
	apiv1.WriteError(ctxAPI, apimodel.NewRateLimitError("RATE_LIMITED", "请求过于频繁", 12))
	if wAPI.Code != http.StatusTooManyRequests || wAPI.Header().Get("Retry-After") != "12" {
		t.Fatalf("api unexpected response: status=%d retry-after=%q", wAPI.Code, wAPI.Header().Get("Retry-After"))
	}

	wAdmin := httptest.NewRecorder()
	ctxAdmin, _ := gin.CreateTestContext(wAdmin)
	adminhttpkit.WriteError(ctxAdmin, adminmodel.NewRateLimitError("QUOTA_EXCEEDED", "配额已耗尽", 60))
	if wAdmin.Code != http.StatusTooManyRequests || wAdmin.Header().Get("Retry-After") != "60" {
		t.Fatalf("admin unexpected response: status=%d retry-after=%q", wAdmin.Code, wAdmin.Header().Get("Retry-After"))
	}
}
