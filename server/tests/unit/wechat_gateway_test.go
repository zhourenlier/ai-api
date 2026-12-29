package unit_test

import (
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/paygateway"
	"project.com/pkg/paygateway/wechat"
)

func TestWechatGatewayFullLifecycleAndDualVerify(t *testing.T) {
	mchPriv, mchPrivPEM := generateTestRSAKey(t)
	platPriv, platPubPEM, platCertPEM, platSerial := generateTestPlatformCert(t)
	apiV3Key := "0123456789abcdef0123456789abcdef"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "WECHATPAY2-SHA256-RSA2048 ") {
			http.Error(w, `{"code":"SIGN_ERROR","message":"missing auth"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v3/pay/transactions/jsapi":
			_, _ = w.Write([]byte(`{"prepay_id":"wx_prepay_jsapi_001"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v3/pay/transactions/h5":
			_, _ = w.Write([]byte(`{"h5_url":"https://wx.tenpay.com/cgi-bin/mmpayweb-bin/checkmweb?prepay_id=wx_h5_001"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v3/pay/transactions/app":
			_, _ = w.Write([]byte(`{"prepay_id":"wx_prepay_app_001"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v3/pay/transactions/native":
			_, _ = w.Write([]byte(`{"code_url":"weixin://wxpay/bizpayurl?pr=native001"}`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v3/pay/transactions/out-trade-no/"):
			_, _ = w.Write([]byte(`{"out_trade_no":"ORD20261228091319331830B70CW2","transaction_id":"420000202612280001","trade_state":"SUCCESS","success_time":"2026-12-28T17:30:00+08:00","attach":"p=1&a=8","amount":{"total":1990,"payer_total":1990}}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/close"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/v3/refund/domestic/refunds":
			_, _ = w.Write([]byte(`{"refund_id":"503000202612280001","out_refund_no":"RFD001","out_trade_no":"ORD20261228091319331830B70CW2","status":"PROCESSING","amount":{"refund":1990,"total":1990}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v3/refund/domestic/refunds/RFD001":
			_, _ = w.Write([]byte(`{"refund_id":"503000202612280001","out_refund_no":"RFD001","out_trade_no":"ORD20261228091319331830B70CW2","status":"SUCCESS","success_time":"2026-12-28T17:35:00+08:00","amount":{"refund":1990,"total":1990}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v3/refund/domestic/refunds/RFD_FAIL":
			_, _ = w.Write([]byte(`{"refund_id":"503000202612280002","out_refund_no":"RFD_FAIL","out_trade_no":"ORD20261228091319331830B70CW2","status":"ABNORMAL","amount":{"refund":1990,"total":1990}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v3/certificates":
			encCert := encryptTestAEAD(t, apiV3Key, "certificate", "nonce1234567", []byte(platCertPEM))
			resp := map[string]any{
				"data": []map[string]any{{
					"serial_no": platSerial,
					"encrypt_certificate": map[string]any{
						"algorithm":       "AEAD_AES_256_GCM",
						"nonce":           "nonce1234567",
						"associated_data": "certificate",
						"ciphertext":      encCert,
					},
				}},
			}
			_ = json.NewEncoder(w).Encode(resp)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cache := wechat.NewClientCache()
	cache.SetBaseURL(srv.URL)
	gw := wechat.NewGatewayWithCache(cache)

	credsPubMode := &paygateway.AccountCredentials{
		AccountID:  8,
		Code:       "wx_main",
		Provider:   sharedmodel.PayChannelWechat,
		MchID:      "1900009851",
		AppID:      "wx_default_app",
		SignMode:   sharedmodel.PaymentSignModePublicKey,
		PrivateKey: mchPrivPEM,
		Wechat: &paygateway.WechatCredentials{
			APIV3Key:    apiV3Key,
			SerialNo:    "SERIAL_MCH_001",
			PublicKeyID: "PUB_KEY_ID_001",
			PublicKey:   platPubPEM,
			AppIDs: sharedmodel.PaymentAccountWechatAppIDs{
				MP:      "wx_mp_001",
				MiniApp: "wx_mini_001",
				App:     "wx_app_001",
			},
		},
		UpdatedAt: time.Now().UTC(),
	}

	ctx := context.Background()
	expireAt := time.Now().UTC().Add(2 * time.Hour)
	orderNo := "ORD20261228091319331830B70C"
	subNo := wechat.EncodeOutTradeNo(orderNo, 2)
	if len(subNo) > 32 || wechat.DecodeOrderNo(subNo) != orderNo {
		t.Fatalf("unexpected sub order no encoding: %s -> %s", subNo, wechat.DecodeOrderNo(subNo))
	}

	// 1. JSAPI 下单与二次签名验证
	jsIntent, err := gw.InitiatePay(ctx, paygateway.PayRequest{
		OrderNo:        orderNo,
		PlanName:       "高级会员月卡",
		PayableCents:   1990,
		TradeType:      sharedmodel.PayTradeTypeJSAPI,
		NotifyURL:      "https://pay.example.com/webhooks/wechat/notify/wx_main",
		ExpireAt:       expireAt,
		PassbackParams: wechat.EncodeAttach(1, 8),
		OpenID:         "oUpF8uMuAJO_M2pxb1Q9zNjWeS6o",
		Credentials:    credsPubMode,
		Extra:          map[string]any{"outTradeNo": subNo},
	})
	if err != nil {
		t.Fatalf("jsapi initiate failed: %v", err)
	}
	if jsIntent.JSAPIParams["appId"] != "wx_mp_001" || jsIntent.JSAPIParams["signType"] != "RSA" || jsIntent.JSAPIParams["paySign"] == "" {
		t.Fatalf("unexpected jsapi params: %+v", jsIntent.JSAPIParams)
	}
	_ = mchPriv

	// 2. H5 下单验证 redirect_url 拼接
	h5Intent, err := gw.InitiatePay(ctx, paygateway.PayRequest{
		OrderNo:      orderNo,
		PayableCents: 1990,
		TradeType:    sharedmodel.PayTradeTypeH5,
		NotifyURL:    "https://pay.example.com/webhooks/wechat/notify/wx_main",
		ReturnURL:    "https://pay.example.com/pay/demo/" + orderNo + "?returning=1",
		ExpireAt:     expireAt,
		ClientIP:     "1.2.3.4",
		Credentials:  credsPubMode,
	})
	if err != nil || !strings.Contains(h5Intent.PayURL, "redirect_url=") {
		t.Fatalf("h5 initiate failed: err=%v url=%s", err, h5Intent.PayURL)
	}

	// 3. App & Native 下单
	appIntent, err := gw.InitiatePay(ctx, paygateway.PayRequest{
		OrderNo:      orderNo,
		PayableCents: 1990,
		TradeType:    sharedmodel.PayTradeTypeApp,
		NotifyURL:    "https://pay.example.com/webhooks/wechat/notify/wx_main",
		ExpireAt:     expireAt,
		Credentials:  credsPubMode,
	})
	if err != nil || appIntent.ClientParams["appid"] != "wx_app_001" || appIntent.ClientParams["sign"] == "" {
		t.Fatalf("app initiate failed: err=%v params=%+v", err, appIntent.ClientParams)
	}
	qrIntent, err := gw.InitiatePay(ctx, paygateway.PayRequest{
		OrderNo:      orderNo,
		PayableCents: 1990,
		TradeType:    sharedmodel.PayTradeTypeQR,
		NotifyURL:    "https://pay.example.com/webhooks/wechat/notify/wx_main",
		ExpireAt:     expireAt,
		Credentials:  credsPubMode,
	})
	if err != nil || !strings.HasPrefix(qrIntent.QRCode, "weixin://") {
		t.Fatalf("native initiate failed: err=%v qr=%s", err, qrIntent.QRCode)
	}

	// 4. 支付回调验签解密（模式1：微信支付公钥 PUB_KEY_ID_001）
	payPlain := []byte(`{"appid":"wx_mp_001","mchid":"1900009851","out_trade_no":"ORD20261228091319331830B70CW2","transaction_id":"420000202612280001","trade_state":"SUCCESS","success_time":"2026-12-28T17:30:00+08:00","attach":"p=1&a=8","amount":{"total":1990,"payer_total":1990}}`)
	payBody, payHeaders := signTestWechatNotify(t, platPriv, apiV3Key, "PUB_KEY_ID_001", "TRANSACTION.SUCCESS", "transaction", payPlain)
	ev, err := gw.VerifyPayNotify(ctx, paygateway.NotifyInput{Headers: payHeaders, Body: payBody, Credentials: credsPubMode})
	if err != nil {
		t.Fatalf("verify pay notify (pub key mode) failed: %v", err)
	}
	if ev.OrderNo != orderNo || ev.OutTradeNo != subNo || ev.MchID != "1900009851" || ev.PaidCents != 1990 || gw.DecodeCallbackContext(ev.PassbackParams).ProductID != 1 {
		t.Fatalf("unexpected verified pay event: %+v", ev)
	}

	// 5. 篡改签名、过期时间戳（防重放）及 mchid 不匹配必须被拦截
	badHeaders := map[string]string{
		"Wechatpay-Timestamp": payHeaders["Wechatpay-Timestamp"],
		"Wechatpay-Nonce":     payHeaders["Wechatpay-Nonce"],
		"Wechatpay-Serial":    payHeaders["Wechatpay-Serial"],
		"Wechatpay-Signature": base64.StdEncoding.EncodeToString([]byte("forged-sig")),
	}
	if _, err = gw.VerifyPayNotify(ctx, paygateway.NotifyInput{Headers: badHeaders, Body: payBody, Credentials: credsPubMode}); err == nil {
		t.Fatal("expected forged wechat signature to fail")
	}
	staleBody, staleHeaders := signTestWechatNotifyAt(t, platPriv, apiV3Key, "PUB_KEY_ID_001", "TRANSACTION.SUCCESS", "transaction", payPlain, time.Now().Add(-10*time.Minute))
	if _, err = gw.VerifyPayNotify(ctx, paygateway.NotifyInput{Headers: staleHeaders, Body: staleBody, Credentials: credsPubMode}); err == nil {
		t.Fatal("expected stale wechat timestamp (>5m) to be rejected")
	}
	wrongMchPlain := []byte(`{"appid":"wx_mp_001","mchid":"9999999999","out_trade_no":"ORD20261228091319331830B70CW2","transaction_id":"420000202612280001","trade_state":"SUCCESS","success_time":"2026-12-28T17:30:00+08:00","attach":"p=1&a=8","amount":{"total":1990,"payer_total":1990}}`)
	wrongMchBody, wrongMchHeaders := signTestWechatNotify(t, platPriv, apiV3Key, "PUB_KEY_ID_001", "TRANSACTION.SUCCESS", "transaction", wrongMchPlain)
	if _, err = gw.VerifyPayNotify(ctx, paygateway.NotifyInput{Headers: wrongMchHeaders, Body: wrongMchBody, Credentials: credsPubMode}); err == nil {
		t.Fatal("expected mchid mismatch to be rejected")
	}

	// 6. 模式2：平台证书自动拉取（/v3/certificates）+ 退款成功/失败异步通知解密
	credsCertMode := *credsPubMode
	wxCert := *credsPubMode.Wechat
	wxCert.PublicKeyID = ""
	wxCert.PublicKey = ""
	wxCert.PlatformCert = ""
	credsCertMode.SignMode = sharedmodel.PaymentSignModeCert
	credsCertMode.Wechat = &wxCert
	credsCertMode.UpdatedAt = time.Now().UTC().Add(time.Second)

	refundPlain := []byte(`{"mchid":"1900009851","out_trade_no":"ORD20261228091319331830B70CW2","out_refund_no":"RFD001","refund_id":"503000202612280001","refund_status":"SUCCESS","success_time":"2026-12-28T17:35:00+08:00","amount":{"total":1990,"refund":1990}}`)
	rfBody, rfHeaders := signTestWechatNotify(t, platPriv, apiV3Key, platSerial, "REFUND.SUCCESS", "refund", refundPlain)
	rfEv, err := gw.VerifyRefundNotify(ctx, paygateway.NotifyInput{Headers: rfHeaders, Body: rfBody, Credentials: &credsCertMode})
	if err != nil {
		t.Fatalf("verify refund notify (cert auto-download mode) failed: %v", err)
	}
	if rfEv.OrderNo != orderNo || rfEv.RefundNo != "RFD001" || rfEv.ChannelRefundNo != "503000202612280001" || rfEv.Failed {
		t.Fatalf("unexpected verified refund event: %+v", rfEv)
	}
	refundClosedPlain := []byte(`{"mchid":"1900009851","out_trade_no":"ORD20261228091319331830B70CW2","out_refund_no":"RFD_FAIL","refund_id":"503000202612280002","refund_status":"ABNORMAL","amount":{"total":1990,"refund":1990}}`)
	rfFailBody, rfFailHeaders := signTestWechatNotify(t, platPriv, apiV3Key, "PUB_KEY_ID_001", "REFUND.ABNORMAL", "refund", refundClosedPlain)
	rfFailEv, err := gw.VerifyRefundNotify(ctx, paygateway.NotifyInput{Headers: rfFailHeaders, Body: rfFailBody, Credentials: credsPubMode})
	if err != nil || !rfFailEv.Failed {
		t.Fatalf("expected Failed=true for REFUND.ABNORMAL, got err=%v ev=%+v", err, rfFailEv)
	}

	// 7. 主动查单、关单、发起异步退款（PROCESSING -> Succeeded=false）与主动查退款（成功 & ABNORMAL 失败）
	qEv, err := gw.QueryPay(ctx, paygateway.QueryPayRequest{OrderNo: subNo, Credentials: credsPubMode})
	if err != nil || qEv.OrderNo != orderNo || qEv.OutTradeNo != subNo {
		t.Fatalf("query pay failed: err=%v ev=%+v", err, qEv)
	}
	if err = gw.ClosePay(ctx, paygateway.ClosePayRequest{OrderNo: subNo, Credentials: credsPubMode}); err != nil {
		t.Fatalf("close pay failed: %v", err)
	}
	rfRes, err := gw.InitiateRefund(ctx, paygateway.RefundRequest{
		RefundNo:    "RFD001",
		OrderNo:     subNo,
		RefundCents: 1990,
		TotalCents:  1990,
		NotifyURL:   "https://pay.example.com/webhooks/wechat/refund-notify/wx_main/1",
		Credentials: credsPubMode,
	})
	if err != nil || rfRes.Succeeded || rfRes.ChannelRefundNo != "503000202612280001" {
		t.Fatalf("expected PROCESSING async refund result, got err=%v res=%+v", err, rfRes)
	}
	qrEv, err := gw.QueryRefund(ctx, paygateway.QueryRefundRequest{RefundNo: "RFD001", OrderNo: orderNo, Credentials: credsPubMode})
	if err != nil || qrEv.ChannelRefundNo != "503000202612280001" {
		t.Fatalf("query refund failed: err=%v ev=%+v", err, qrEv)
	}
	if qrFailEv, qrFailErr := gw.QueryRefund(ctx, paygateway.QueryRefundRequest{RefundNo: "RFD_FAIL", OrderNo: orderNo, Credentials: credsPubMode}); !errors.Is(qrFailErr, paygateway.ErrRefundFailed) || !qrFailEv.Failed {
		t.Fatalf("expected ErrRefundFailed on ABNORMAL refund query, got err=%v ev=%+v", qrFailErr, qrFailEv)
	}

	// 8. OAuth 静默授权 state 签发与防篡改校验
	codec := paygateway.NewPayTokenCodec("test-master-secret")
	state := codec.SignCheckoutOAuthState("demo", orderNo, "tok_123", time.Now().UTC())
	parsedState, err := codec.VerifyCheckoutOAuthState(state, time.Now().UTC())
	if err != nil || parsedState.ProductKey != "demo" || parsedState.OrderNo != orderNo || parsedState.PayToken != "tok_123" {
		t.Fatalf("oauth state round-trip failed: err=%v parsed=%+v", err, parsedState)
	}
	if _, err = codec.VerifyCheckoutOAuthState(state+"x", time.Now().UTC()); !errors.Is(err, paygateway.ErrInvalidPayToken) {
		t.Fatalf("expected ErrInvalidPayToken on tampered state, got %v", err)
	}
}

func generateTestRSAKey(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatalf("marshal pkcs8: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	return priv, string(pemBytes)
}

func generateTestPlatformCert(t *testing.T) (*rsa.PrivateKey, string, string, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate platform key: %v", err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatalf("marshal pkix: %v", err)
	}
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))
	serialNum := big.NewInt(0x1A2B3C4D5E)
	tmpl := &x509.Certificate{
		SerialNumber: serialNum,
		Subject:      pkix.Name{CommonName: "WechatPayTestPlatform"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	certDER, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create self-signed cert: %v", err)
	}
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER}))
	return priv, pubPEM, certPEM, strings.ToUpper(serialNum.Text(16))
}

func encryptTestAEAD(t *testing.T, key, aad, nonce string, plain []byte) string {
	t.Helper()
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		t.Fatalf("aes cipher: %v", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatalf("aes gcm: %v", err)
	}
	sealed := gcm.Seal(nil, []byte(nonce), plain, []byte(aad))
	return base64.StdEncoding.EncodeToString(sealed)
}

func signTestWechatNotify(t *testing.T, platPriv *rsa.PrivateKey, apiV3Key, serial, eventType, origType string, plain []byte) ([]byte, map[string]string) {
	return signTestWechatNotifyAt(t, platPriv, apiV3Key, serial, eventType, origType, plain, time.Now())
}

func signTestWechatNotifyAt(t *testing.T, platPriv *rsa.PrivateKey, apiV3Key, serial, eventType, origType string, plain []byte, at time.Time) ([]byte, map[string]string) {
	t.Helper()
	nonce := "123456789012"
	aad := origType
	ct := encryptTestAEAD(t, apiV3Key, aad, nonce, plain)
	env := map[string]any{
		"id":            "EV-20261228-001",
		"create_time":   at.UTC().Format(time.RFC3339),
		"event_type":    eventType,
		"resource_type": "encrypt-resource",
		"resource": map[string]any{
			"algorithm":       "AEAD_AES_256_GCM",
			"ciphertext":      ct,
			"associated_data": aad,
			"original_type":   origType,
			"nonce":           nonce,
		},
	}
	body, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal notify envelope: %v", err)
	}
	ts := fmt.Sprintf("%d", at.Unix())
	hdrNonce := "HDRNONCE123456"
	msg := fmt.Sprintf("%s\n%s\n%s\n", ts, hdrNonce, string(body))
	digest := sha256.Sum256([]byte(msg))
	sig, err := rsa.SignPKCS1v15(rand.Reader, platPriv, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("sign notify: %v", err)
	}
	return body, map[string]string{
		"Wechatpay-Timestamp": ts,
		"Wechatpay-Nonce":     hdrNonce,
		"Wechatpay-Serial":    serial,
		"Wechatpay-Signature": base64.StdEncoding.EncodeToString(sig),
	}
}
