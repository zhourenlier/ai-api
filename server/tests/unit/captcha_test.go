package unit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/captcha"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	apiv1 "project.com/services/api/api/v1"
	apimodel "project.com/services/api/model"
	"project.com/services/common"
)

type stubCaptchaService struct {
	challenge apimodel.SlideCaptchaChallenge
	verifyRes apimodel.SlideCaptchaVerifyResult
	lastInput apimodel.SlideCaptchaVerifyInput
	err       error
}

func (s *stubCaptchaService) CreateSlide(_ context.Context, _ apimodel.ProductTarget, _ string) (apimodel.SlideCaptchaChallenge, error) {
	if s.err != nil {
		return apimodel.SlideCaptchaChallenge{}, s.err
	}
	return s.challenge, nil
}

func (s *stubCaptchaService) VerifySlide(_ context.Context, _ apimodel.ProductTarget, input apimodel.SlideCaptchaVerifyInput) (apimodel.SlideCaptchaVerifyResult, error) {
	s.lastInput = input
	if s.err != nil {
		return apimodel.SlideCaptchaVerifyResult{}, s.err
	}
	return s.verifyRes, nil
}

func TestSlideCaptchaGeneratorAndTolerance(t *testing.T) {
	gen, err := captcha.NewSlideGenerator()
	if err != nil {
		t.Fatalf("new slide generator: %v", err)
	}
	challenge, err := gen.Generate()
	if err != nil {
		t.Fatalf("generate slide challenge: %v", err)
	}
	if !strings.HasPrefix(challenge.ImageBase64, "data:image/") || !strings.HasPrefix(challenge.ThumbBase64, "data:image/") {
		t.Fatalf("expected data:image/ base64 outputs")
	}
	if challenge.MasterWidth <= 0 || challenge.MasterHeight <= 0 || challenge.TileWidth <= 0 || challenge.TileHeight <= 0 {
		t.Fatalf("expected positive image dimensions, got %+v", challenge)
	}
	if !gen.CheckPoint(challenge.TargetX, challenge.TargetY, challenge.TargetX, challenge.TargetY, 5) {
		t.Fatalf("expected exact target coordinate to pass")
	}
	if !gen.CheckPoint(challenge.TargetX+4, challenge.TargetY-3, challenge.TargetX, challenge.TargetY, 5) {
		t.Fatalf("expected coordinate within +-5px tolerance to pass")
	}
	if gen.CheckPoint(challenge.TargetX+25, challenge.TargetY, challenge.TargetX, challenge.TargetY, 5) {
		t.Fatalf("expected coordinate outside tolerance to fail")
	}
}

func TestCaptchaRedisKeysAndDegradedStore(t *testing.T) {
	chKey := rediskeys.CaptchaChallenge(7, "dev:with:colon", "cap-1")
	if !strings.HasPrefix(chKey, "captcha:slide:challenge:7:") || !strings.HasSuffix(chKey, ":cap-1") {
		t.Fatalf("unexpected captcha challenge key: %q", chKey)
	}
	tkKey := rediskeys.CaptchaTicket(7, "dev:with:colon", "ticket:raw")
	if !strings.HasPrefix(tkKey, "captcha:slide:ticket:7:") || strings.Contains(tkKey, "ticket:raw") {
		t.Fatalf("expected hashed ticket key, got %q", tkKey)
	}
	degradedClient, cleanup := redisx.NewClientFromConfig(conf.Redis{Addr: ""}, nil)
	defer cleanup()
	store := redisx.NewCaptchaStore(degradedClient)
	if err := store.SaveChallenge(context.Background(), 7, "dev-1", "cap-1", redisx.SlideChallengePoint{X: 10, Y: 20}, 0); !errors.Is(err, redisx.ErrRedisUnavailable) {
		t.Fatalf("expected ErrRedisUnavailable on disabled redis, got %v", err)
	}
	if _, err := store.ConsumeTicket(context.Background(), 7, "dev-1", "t-1"); !errors.Is(err, redisx.ErrRedisUnavailable) {
		t.Fatalf("expected ErrRedisUnavailable on disabled redis ticket consume, got %v", err)
	}
}

func TestCaptchaHTTPRoutesAndSmsTicketForwarding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	productResolver := common.NewProductResolverMiddleware(&stubProductLookup{
		items: map[string]common.ProductContext{
			"test": {ID: 7, Key: "test", DBName: "project_test", Status: sharedmodel.ProductStatusReady},
		},
	})
	capStub := &stubCaptchaService{
		challenge: apimodel.SlideCaptchaChallenge{
			CaptchaID:     "cap-http-1",
			ImageBase64:   "data:image/jpeg;base64,AAA",
			ThumbBase64:   "data:image/png;base64,BBB",
			TileX:         12,
			TileY:         44,
			TileWidth:     50,
			TileHeight:    50,
			MasterWidth:   300,
			MasterHeight:  220,
			ExpireSeconds: 120,
		},
		verifyRes: apimodel.SlideCaptchaVerifyResult{
			CaptchaTicket: "ticket-http-001",
			ExpireSeconds: 120,
		},
	}
	smsStub := &stubSmsService{
		result: apimodel.SmsSendResult{
			MessageID:       "msg-cap-001",
			Scene:           sharedmodel.SmsSceneLogin,
			CooldownSeconds: 60,
			ExpireSeconds:   300,
		},
	}

	router := gin.New()
	group := router.Group("/api/v1", productResolver.Handler(), common.NewDeviceResolverMiddleware().Handler())
	capSrv := apiv1.NewCaptchaServer(capStub)
	smsSrv := apiv1.NewSmsServer(smsStub)
	group.POST("/captcha/slide", capSrv.CreateSlide)
	group.POST("/captcha/slide/verify", capSrv.VerifySlide)
	group.POST("/sms/send", smsSrv.Send)

	// 1. 生成拼图挑战
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/captcha/slide", nil)
	reqCreate.Header.Set("X-Product-Key", "test")
	reqCreate.Header.Set("X-Device-Code", "dev-cap-01")
	wCreate := httptest.NewRecorder()
	router.ServeHTTP(wCreate, reqCreate)
	if wCreate.Code != http.StatusOK || !strings.Contains(wCreate.Body.String(), `"captchaId":"cap-http-1"`) {
		t.Fatalf("expected 200 with captchaId, got %d body=%s", wCreate.Code, wCreate.Body.String())
	}

	// 2. 核验拼图坐标获取票据
	reqVerify := httptest.NewRequest(http.MethodPost, "/api/v1/captcha/slide/verify", strings.NewReader(`{"captchaId":"cap-http-1","x":120,"y":44}`))
	reqVerify.Header.Set("Content-Type", "application/json")
	reqVerify.Header.Set("X-Product-Key", "test")
	reqVerify.Header.Set("X-Device-Code", "dev-cap-01")
	wVerify := httptest.NewRecorder()
	router.ServeHTTP(wVerify, reqVerify)
	if wVerify.Code != http.StatusOK || !strings.Contains(wVerify.Body.String(), `"captchaTicket":"ticket-http-001"`) {
		t.Fatalf("expected 200 with captchaTicket, got %d body=%s", wVerify.Code, wVerify.Body.String())
	}
	if capStub.lastInput.DeviceCode != "dev-cap-01" || capStub.lastInput.X != 120 || capStub.lastInput.Y != 44 {
		t.Fatalf("unexpected verify input: %+v", capStub.lastInput)
	}

	// 3. 发短信透传 captchaTicket 与 deviceCode（普通 C 端 SkipCaptcha=false）
	reqSms := httptest.NewRequest(http.MethodPost, "/api/v1/sms/send", strings.NewReader(`{"phone":"13500135000","scene":"login","captchaTicket":"ticket-http-001"}`))
	reqSms.Header.Set("Content-Type", "application/json")
	reqSms.Header.Set("X-Product-Key", "test")
	reqSms.Header.Set("X-Device-Code", "dev-cap-01")
	wSms := httptest.NewRecorder()
	router.ServeHTTP(wSms, reqSms)
	if wSms.Code != http.StatusOK || smsStub.lastInput.CaptchaTicket != "ticket-http-001" || smsStub.lastInput.DeviceCode != "dev-cap-01" || smsStub.lastInput.SkipCaptcha {
		t.Fatalf("unexpected sms ticket forwarding: status=%d input=%+v", wSms.Code, smsStub.lastInput)
	}
}
