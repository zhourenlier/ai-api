package unit_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/paygateway"
	"project.com/pkg/paygateway/alipay"
)

// generateTestRSA2KeyPair 生成本地测试用的 RSA-2048 私钥与公钥（去掉 PEM 头尾，兼容 smartwalle/alipay/v3）。
func generateTestRSA2KeyPair(t *testing.T) (*rsa.PrivateKey, string, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	privDER := x509.MarshalPKCS1PrivateKey(priv)
	privPEM := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: privDER}))
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatalf("marshal public key: %v", err)
	}
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))
	return priv, privPEM, pubPEM
}

// signAlipayNotifyForm 使用测试 RSA2 私钥按支付宝官方 ASCII 排序规范生成合法回调表单签名。
func signAlipayNotifyForm(t *testing.T, priv *rsa.PrivateKey, values url.Values) string {
	t.Helper()
	keys := make([]string, 0, len(values))
	for k := range values {
		if k == "sign" || k == "sign_type" || values.Get(k) == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+values.Get(k))
	}
	content := strings.Join(parts, "&")
	digest := sha256.Sum256([]byte(content))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("sign alipay form: %v", err)
	}
	values.Set("sign_type", "RSA2")
	values.Set("sign", base64.StdEncoding.EncodeToString(sig))
	return values.Encode()
}

func TestPayGatewayCryptoAndToken(t *testing.T) {
	cipher := paygateway.NewSecretCipher("test-master-secret-key-32bytes!!")
	enc, err := cipher.Encrypt("super-secret-private-key")
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}
	if enc == "" || enc == "super-secret-private-key" {
		t.Fatalf("expected encrypted ciphertext, got %q", enc)
	}
	plain, err := cipher.Decrypt(enc)
	if err != nil || plain != "super-secret-private-key" {
		t.Fatalf("decrypt mismatch: plain=%q err=%v", plain, err)
	}

	codec := paygateway.NewPayTokenCodec("test-master-secret-key-32bytes!!")
	now := time.Now().UTC()
	token := codec.Sign(7, "ORD20261228123456ABCDE", now.Add(time.Hour))
	if err := codec.Verify(token, 7, "ORD20261228123456ABCDE", now); err != nil {
		t.Fatalf("expected valid pay token, got err=%v", err)
	}
	if err := codec.Verify(token, 8, "ORD20261228123456ABCDE", now); !errors.Is(err, paygateway.ErrInvalidPayToken) {
		t.Fatalf("expected product mismatch rejected, got %v", err)
	}
	if err := codec.Verify(token, 7, "ORD20261228123456ABCDE", now.Add(2*time.Hour)); !errors.Is(err, paygateway.ErrInvalidPayToken) {
		t.Fatalf("expected expired pay token rejected, got %v", err)
	}
}

func TestAlipayAmountConversionAndWindow(t *testing.T) {
	if got := alipay.CentsToYuan(1999); got != "19.99" {
		t.Fatalf("CentsToYuan(1999) = %s", got)
	}
	if got, err := alipay.YuanToCents("19.99"); err != nil || got != 1999 {
		t.Fatalf("YuanToCents(19.99) = %d, err=%v", got, err)
	}
	if got, err := alipay.YuanToCents("100"); err != nil || got != 10000 {
		t.Fatalf("YuanToCents(100) = %d, err=%v", got, err)
	}
	if _, err := alipay.YuanToCents("19.999"); err == nil {
		t.Fatalf("expected 3 decimal places rejected")
	}

	_, privPEM, pubPEM := generateTestRSA2KeyPair(t)
	gw := alipay.NewGateway()
	creds := &paygateway.AccountCredentials{
		AccountID:  1,
		Code:       "ali_test",
		Provider:   sharedmodel.PayChannelAlipay,
		AppID:      "2021000123456789",
		SignMode:   sharedmodel.PaymentSignModePublicKey,
		IsSandbox:  true,
		PrivateKey: privPEM,
		Alipay: &paygateway.AlipayCredentials{
			PublicKey: pubPEM,
		},
	}

	// 距离临时单清理不足 5 分钟时必须拒绝拉起
	_, err := gw.InitiatePay(context.Background(), paygateway.PayRequest{
		OrderNo:      "ORD_EXPIRED_WIN",
		PlanName:     "高级会员月卡",
		PayableCents: 1990,
		TradeType:    sharedmodel.PayTradeTypePage,
		ExpireAt:     time.Now().UTC().Add(3 * time.Minute),
		Credentials:  creds,
	})
	if !errors.Is(err, paygateway.ErrPayWindowExpired) {
		t.Fatalf("expected ErrPayWindowExpired, got %v", err)
	}

	// 正常 3 天内拉起 page / wap / app 均应返回对应参数
	for _, tradeType := range []string{sharedmodel.PayTradeTypePage, sharedmodel.PayTradeTypeWap, sharedmodel.PayTradeTypeApp} {
		intent, payErr := gw.InitiatePay(context.Background(), paygateway.PayRequest{
			OrderNo:        "ORD_OK_" + tradeType,
			PlanName:       "高级会员月卡",
			PayableCents:   1990,
			TradeType:      tradeType,
			NotifyURL:      "http://127.0.0.1:8002/webhooks/alipay/notify/ali_test",
			ReturnURL:      "http://127.0.0.1:8002/pay/test/ORD_OK_" + tradeType + "?token=abc&returning=1",
			PassbackParams: alipay.EncodePassback(1, 1),
			ExpireAt:       time.Now().UTC().Add(72 * time.Hour),
			Credentials:    creds,
		})
		if payErr != nil {
			t.Fatalf("InitiatePay(%s) failed: %v", tradeType, payErr)
		}
		if tradeType == sharedmodel.PayTradeTypeApp {
			if intent.OrderStr == "" {
				t.Fatalf("expected non-empty orderStr for app pay")
			}
		} else if !strings.Contains(intent.PayURL, "alipay") {
			t.Fatalf("expected alipay gateway url for %s, got %s", tradeType, intent.PayURL)
		}
	}
}

func TestAlipayVerifyPayAndRefundNotify(t *testing.T) {
	priv, privPEM, pubPEM := generateTestRSA2KeyPair(t)
	gw := alipay.NewGateway()
	creds := &paygateway.AccountCredentials{
		AccountID:  10,
		Code:       "ali_main",
		Provider:   sharedmodel.PayChannelAlipay,
		MchID:      "2088102146225135",
		AppID:      "2021000999888777",
		SignMode:   sharedmodel.PaymentSignModePublicKey,
		IsSandbox:  true,
		PrivateKey: privPEM,
		Alipay: &paygateway.AlipayCredentials{
			PublicKey: pubPEM,
		},
	}

	// 校验支付宝 A{seq} 子单号编解码
	aliSub := gw.ExternalOrderNo("ORD2026122800001", 2)
	if aliSub != "ORD2026122800001A2" || gw.InternalOrderNo(aliSub) != "ORD2026122800001" {
		t.Fatalf("unexpected alipay sub order no: %s -> %s", aliSub, gw.InternalOrderNo(aliSub))
	}

	// 1. 合法 TRADE_SUCCESS 回调验签通过（含 A2 后缀还原与 seller_id -> MchID）
	form := url.Values{}
	form.Set("app_id", creds.AppID)
	form.Set("seller_id", "2088102146225135")
	form.Set("out_trade_no", aliSub)
	form.Set("trade_no", "2026122822001400000001")
	form.Set("trade_status", "TRADE_SUCCESS")
	form.Set("total_amount", "29.90")
	form.Set("gmt_payment", "2026-12-28 16:00:00")
	form.Set("passback_params", gw.EncodeCallbackContext(3, 10))
	signedBody := signAlipayNotifyForm(t, priv, form)

	event, err := gw.VerifyPayNotify(context.Background(), paygateway.NotifyInput{
		Body:        []byte(signedBody),
		Credentials: creds,
	})
	if err != nil {
		t.Fatalf("VerifyPayNotify failed: %v", err)
	}
	if event.OrderNo != "ORD2026122800001" || event.OutTradeNo != aliSub || event.MchID != "2088102146225135" || event.PaidCents != 2990 || event.ChannelTradeNo != "2026122822001400000001" {
		t.Fatalf("unexpected verified event: %+v", event)
	}

	// 2. 篡改金额后验签必须失败
	tampered := strings.Replace(signedBody, "29.90", "0.01", 1)
	if _, err := gw.VerifyPayNotify(context.Background(), paygateway.NotifyInput{
		Body:        []byte(tampered),
		Credentials: creds,
	}); err == nil {
		t.Fatalf("expected tampered amount signature verification to fail")
	}

	// 3. WAIT_BUYER_PAY 合法签名但返回 ErrNotifyIgnored
	waitForm := url.Values{}
	waitForm.Set("app_id", creds.AppID)
	waitForm.Set("out_trade_no", "ORD2026122800002")
	waitForm.Set("trade_no", "2026122822001400000002")
	waitForm.Set("trade_status", "WAIT_BUYER_PAY")
	waitForm.Set("total_amount", "29.90")
	if _, err := gw.VerifyPayNotify(context.Background(), paygateway.NotifyInput{
		Body:        []byte(signAlipayNotifyForm(t, priv, waitForm)),
		Credentials: creds,
	}); !errors.Is(err, paygateway.ErrNotifyIgnored) {
		t.Fatalf("expected ErrNotifyIgnored for WAIT_BUYER_PAY, got %v", err)
	}

	// 4. 退款异步回调 TRADE_CLOSED + refund_fee 验签通过
	refundForm := url.Values{}
	refundForm.Set("app_id", creds.AppID)
	refundForm.Set("out_trade_no", "ORD2026122800001")
	refundForm.Set("out_biz_no", "RFD2026122800001")
	refundForm.Set("trade_no", "2026122822001400000001")
	refundForm.Set("trade_status", "TRADE_CLOSED")
	refundForm.Set("refund_fee", "29.90")
	refundForm.Set("gmt_refund", "2026-12-28 16:10:00")
	refundEvent, err := gw.VerifyRefundNotify(context.Background(), paygateway.NotifyInput{
		Body:        []byte(signAlipayNotifyForm(t, priv, refundForm)),
		Credentials: creds,
	})
	if err != nil {
		t.Fatalf("VerifyRefundNotify failed: %v", err)
	}
	if refundEvent.RefundNo != "RFD2026122800001" || refundEvent.RefundCents != 2990 {
		t.Fatalf("unexpected refund event: %+v", refundEvent)
	}
}
