package unit

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/auth"
	"project.com/pkg/cryptox"
	"project.com/pkg/httpx"
	"project.com/pkg/internalauth"
	"project.com/pkg/observability"
	adminv1 "project.com/services/admin/api/v1"
	"project.com/services/common"
)

func mustTestCipher(t *testing.T) *cryptox.Cipher {
	t.Helper()
	priv, _, err := cryptox.GeneratePrivateKey(2048)
	if err != nil {
		t.Fatalf("GeneratePrivateKey failed: %v", err)
	}
	c, err := cryptox.NewFromPrivateKey(priv)
	if err != nil {
		t.Fatalf("NewFromPrivateKey failed: %v", err)
	}
	return c
}

func TestCryptoxRoundTripAndTamperDetection(t *testing.T) {
	cipher := mustTestCipher(t)
	plain := []byte(`{"username":"alice","password":"Password123!"}`)

	env, aesKey, err := cipher.EncryptRequest(plain)
	if err != nil {
		t.Fatalf("EncryptRequest failed: %v", err)
	}
	gotPlain, gotKey, err := cipher.DecryptRequest(env)
	if err != nil {
		t.Fatalf("DecryptRequest failed: %v", err)
	}
	if !bytes.Equal(gotPlain, plain) || !bytes.Equal(gotKey, aesKey) {
		t.Fatalf("decrypted mismatch: got=%s", string(gotPlain))
	}

	// 篡改密文应触发 GCM 认证失败
	tampered := env
	rawCT, _ := base64.StdEncoding.DecodeString(env.Data)
	rawCT[0] ^= 0xff
	tampered.Data = base64.StdEncoding.EncodeToString(rawCT)
	if _, _, err := cipher.DecryptRequest(tampered); err == nil {
		t.Fatal("expected tampered ciphertext to fail decryption")
	}

	// 响应 data 加解密往返
	respPlain := []byte(`{"id":1,"nickname":"Alice"}`)
	encResp, err := cryptox.EncryptResponseData(aesKey, respPlain)
	if err != nil {
		t.Fatalf("EncryptResponseData failed: %v", err)
	}
	gotResp, err := cryptox.DecryptResponseData(aesKey, encResp)
	if err != nil || !bytes.Equal(gotResp, respPlain) {
		t.Fatalf("DecryptResponseData mismatch: err=%v got=%s", err, string(gotResp))
	}
}

func TestCryptoMiddlewareModesAndSysKeyBypassSecurity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cipher := mustTestCipher(t)
	sec := "crypto-syskey-secret-at-least-32-bytes-01"
	jwtVerifier := auth.New(&conf.Configs{
		JwtAuth: conf.JwtAuth{Key: "unit-test-secret-key-at-least-32-chars", ExpireTimeout: time.Hour},
	})
	intVerifier := internalauth.NewVerifier(internalauth.Config{
		Enabled: true,
		MaxTTL:  5 * time.Minute,
		Clients: []internalauth.ClientConfig{
			{ClientID: "crm", Status: 1, Secrets: []string{sec}, AllowedProducts: []string{"*"}, EncryptRequired: false},
		},
	})
	loader := &stubAuthStateLoader{
		found: true,
		state: common.UserAuthState{Status: sharedmodel.UserStatusEnabled, Sessions: map[string]common.UserSessionAuthState{}},
	}
	authMW := common.NewOptionalUserAuthMiddleware(jwtVerifier, nil, observability.NewMetrics()).
		SetStateLoader(loader).
		SetInternalVerifier(intVerifier)
	cryptoMW := common.NewCryptoTransportMiddleware(conf.CryptoModeRequired, cipher)

	router := gin.New()
	router.Use(func(ctx *gin.Context) {
		ctx.Set(common.ProductContextKey, common.ProductContext{ID: 1, Key: "test"})
		ctx.Next()
	})
	router.Use(authMW.Handler(), cryptoMW.Handler())
	router.POST("/api/v1/echo", func(ctx *gin.Context) {
		var body map[string]any
		if err := ctx.ShouldBindJSON(&body); err != nil {
			httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "bad json")
			return
		}
		httpx.Success(ctx, body, "ok")
	})
	router.GET("/api/v1/ping", func(ctx *gin.Context) {
		httpx.Success(ctx, map[string]any{"pong": true}, "ok")
	})

	// 1. required 模式明文请求 -> 400 ENCRYPTION_REQUIRED
	reqPlain := httptest.NewRequest(http.MethodPost, "/api/v1/echo", bytes.NewBufferString(`{"hello":"world"}`))
	reqPlain.Header.Set("Content-Type", "application/json")
	wPlain := httptest.NewRecorder()
	router.ServeHTTP(wPlain, reqPlain)
	if wPlain.Code != http.StatusBadRequest || !bytes.Contains(wPlain.Body.Bytes(), []byte("ENCRYPTION_REQUIRED")) {
		t.Fatalf("expected 400 ENCRYPTION_REQUIRED, got %d body=%s", wPlain.Code, wPlain.Body.String())
	}

	// 2. 伪造 sysKey 请求头不可绕过 required 加密（在 OptionalUserAuth 即被 401 拦截）
	reqFake := httptest.NewRequest(http.MethodPost, "/api/v1/echo", bytes.NewBufferString(`{"hello":"world"}`))
	reqFake.Header.Set("Authorization", "sysKey fake.jwt.token")
	wFake := httptest.NewRecorder()
	router.ServeHTTP(wFake, reqFake)
	if wFake.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for forged sysKey header, got %d body=%s", wFake.Code, wFake.Body.String())
	}

	// 3. 合法验签通过的 sysKey 可豁免 required 加密
	validTok, _ := internalauth.Sign(internalauth.SignInput{ClientID: "crm", Secret: sec, UserID: 9, ProductKey: "test", TTL: time.Minute})
	reqSys := httptest.NewRequest(http.MethodPost, "/api/v1/echo", bytes.NewBufferString(`{"hello":"internal"}`))
	reqSys.Header.Set("Authorization", "sysKey "+validTok)
	reqSys.Header.Set("Content-Type", "application/json")
	wSys := httptest.NewRecorder()
	router.ServeHTTP(wSys, reqSys)
	if wSys.Code != http.StatusOK || wSys.Header().Get(common.HeaderEncrypted) != "" {
		t.Fatalf("expected plain 200 for valid sysKey bypass, got %d enc=%q body=%s", wSys.Code, wSys.Header().Get(common.HeaderEncrypted), wSys.Body.String())
	}

	// 4. POST 加密请求 -> 服务端透明解密业务处理 + 加密响应 data
	env, aesKey, _ := cipher.EncryptRequest([]byte(`{"msg":"secret"}`))
	envBytes, _ := json.Marshal(env)
	reqEnc := httptest.NewRequest(http.MethodPost, "/api/v1/echo", bytes.NewReader(envBytes))
	reqEnc.Header.Set("Content-Type", "application/json")
	reqEnc.Header.Set(common.HeaderEncrypt, cryptox.VersionV1)
	wEnc := httptest.NewRecorder()
	router.ServeHTTP(wEnc, reqEnc)
	if wEnc.Code != http.StatusOK || wEnc.Header().Get(common.HeaderEncrypted) != cryptox.VersionV1 {
		t.Fatalf("expected encrypted 200, got %d enc=%q body=%s", wEnc.Code, wEnc.Header().Get(common.HeaderEncrypted), wEnc.Body.String())
	}
	var respEnv struct {
		Code string               `json:"code"`
		Data cryptox.ResponseData `json:"data"`
	}
	if err := json.Unmarshal(wEnc.Body.Bytes(), &respEnv); err != nil {
		t.Fatalf("unmarshal encrypted response failed: %v", err)
	}
	decData, err := cryptox.DecryptResponseData(aesKey, respEnv.Data)
	if err != nil || !bytes.Contains(decData, []byte(`"secret"`)) {
		t.Fatalf("decrypt response data failed: err=%v data=%s", err, string(decData))
	}

	// 5. GET 加密请求（使用 X-Encrypt-Key）-> 加密响应 data
	wrappedKey, _ := cipher.WrapKey(aesKey)
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	reqGet.Header.Set(common.HeaderEncrypt, cryptox.VersionV1)
	reqGet.Header.Set(common.HeaderEncryptKey, wrappedKey)
	wGet := httptest.NewRecorder()
	router.ServeHTTP(wGet, reqGet)
	if wGet.Code != http.StatusOK || wGet.Header().Get(common.HeaderEncrypted) != cryptox.VersionV1 {
		t.Fatalf("expected encrypted GET 200, got %d body=%s", wGet.Code, wGet.Body.String())
	}

	// 6. 聚合子请求（httpx.WithBatchSubRequest）自动跳过加密
	reqSub := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	reqSub = reqSub.WithContext(httpx.WithBatchSubRequest(reqSub.Context()))
	wSub := httptest.NewRecorder()
	router.ServeHTTP(wSub, reqSub)
	if wSub.Code != http.StatusOK || wSub.Header().Get(common.HeaderEncrypted) != "" {
		t.Fatalf("expected plain 200 for batch subrequest, got %d body=%s", wSub.Code, wSub.Body.String())
	}
}

func TestAdminCryptoDebugServer(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cipher := mustTestCipher(t)
	srv := adminv1.NewCryptoServer(&conf.Configs{Crypto: conf.Crypto{Mode: conf.CryptoModeOptional}}, cipher)
	router := gin.New()
	router.POST("/admin/v1/crypto/encrypt", srv.Encrypt)
	router.POST("/admin/v1/crypto/decrypt", srv.Decrypt)

	// 1. 加密明文
	wEnc := httptest.NewRecorder()
	reqEnc := httptest.NewRequest(http.MethodPost, "/admin/v1/crypto/encrypt", bytes.NewBufferString(`{"plaintext":"{\"a\":1}"}`))
	reqEnc.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(wEnc, reqEnc)
	if wEnc.Code != http.StatusOK {
		t.Fatalf("expected 200 on encrypt, got %d body=%s", wEnc.Code, wEnc.Body.String())
	}
	var encOut struct {
		Data struct {
			Envelope     cryptox.RequestEnvelope `json:"envelope"`
			AESKeyBase64 string                  `json:"aesKeyBase64"`
		} `json:"data"`
	}
	_ = json.Unmarshal(wEnc.Body.Bytes(), &encOut)

	// 2. 解密请求信封
	decReqBody, _ := json.Marshal(map[string]any{"target": "request", "envelope": encOut.Data.Envelope})
	wDecReq := httptest.NewRecorder()
	reqDecReq := httptest.NewRequest(http.MethodPost, "/admin/v1/crypto/decrypt", bytes.NewReader(decReqBody))
	reqDecReq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(wDecReq, reqDecReq)
	if wDecReq.Code != http.StatusOK || !bytes.Contains(wDecReq.Body.Bytes(), []byte(`\"a\":1`)) {
		t.Fatalf("expected decrypted request plaintext, got %d body=%s", wDecReq.Code, wDecReq.Body.String())
	}

	// 3. 用请求 RSA key 解密响应密文
	aesKey, _ := base64.StdEncoding.DecodeString(encOut.Data.AESKeyBase64)
	encResp, _ := cryptox.EncryptResponseData(aesKey, []byte(`{"ok":true}`))
	decRespBody, _ := json.Marshal(map[string]any{
		"target":        "response",
		"key":           encOut.Data.Envelope.Key,
		"encryptedData": encResp,
	})
	wDecResp := httptest.NewRecorder()
	reqDecResp := httptest.NewRequest(http.MethodPost, "/admin/v1/crypto/decrypt", bytes.NewReader(decRespBody))
	reqDecResp.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(wDecResp, reqDecResp)
	if wDecResp.Code != http.StatusOK || !bytes.Contains(wDecResp.Body.Bytes(), []byte(`\"ok\":true`)) {
		t.Fatalf("expected decrypted response plaintext, got %d body=%s", wDecResp.Code, wDecResp.Body.String())
	}
}

func TestCommonMiddlewareCORSAndPanicEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mw := common.NewMiddleware(&conf.Configs{
		Server: conf.Server{Service: "api"},
		Other:  conf.Other{AllowOrigins: []string{"http://localhost:5174"}},
	}, nil)
	router := gin.New()
	router.Use(mw.Common()...)
	router.GET("/panic", func(_ *gin.Context) {
		panic("boom")
	})

	// 1. CORS 预检放行 X-Encrypt / X-Encrypt-Key 并暴露 X-Encrypted
	reqOpt := httptest.NewRequest(http.MethodOptions, "/panic", nil)
	reqOpt.Header.Set("Origin", "http://localhost:5174")
	wOpt := httptest.NewRecorder()
	router.ServeHTTP(wOpt, reqOpt)
	if wOpt.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on OPTIONS, got %d", wOpt.Code)
	}
	allowHeaders := wOpt.Header().Get("Access-Control-Allow-Headers")
	exposeHeaders := wOpt.Header().Get("Access-Control-Expose-Headers")
	if !bytes.Contains([]byte(allowHeaders), []byte("X-Encrypt-Key")) || !bytes.Contains([]byte(exposeHeaders), []byte("X-Encrypted")) {
		t.Fatalf("missing crypto CORS headers: allow=%q expose=%q", allowHeaders, exposeHeaders)
	}

	// 2. Panic 恢复返回统一 JSON 信封并带 requestId
	reqPanic := httptest.NewRequest(http.MethodGet, "/panic", nil)
	reqPanic.Header.Set("X-Request-ID", "req-panic-01")
	wPanic := httptest.NewRecorder()
	router.ServeHTTP(wPanic, reqPanic)
	if wPanic.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on panic, got %d", wPanic.Code)
	}
	var panicEnv struct {
		Code      string `json:"code"`
		RequestID string `json:"requestId"`
	}
	if err := json.Unmarshal(wPanic.Body.Bytes(), &panicEnv); err != nil {
		t.Fatalf("expected valid JSON envelope on panic, got body=%s", wPanic.Body.String())
	}
	if panicEnv.Code != "INTERNAL_ERROR" || panicEnv.RequestID != "req-panic-01" {
		t.Fatalf("unexpected panic envelope: %+v", panicEnv)
	}
}
