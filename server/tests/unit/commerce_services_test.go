package unit_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	sharedmodel "project.com/model"
	"project.com/pkg/httpmw"
	"project.com/pkg/messaging"
	"project.com/pkg/paygateway"
	"project.com/pkg/webhook"
	"project.com/services/admin/api/v1/commerce"
	adminmodel "project.com/services/admin/model"
	"project.com/services/worker/consumer/handlers"
)

func TestWebhookDeliverAndSSRFGuards(t *testing.T) {
	t.Run("success json with signature and callback data", func(t *testing.T) {
		const secret = "top-secret-key"
		var gotSig string
		var gotBody []byte
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotSig = r.Header.Get("X-Callback-Signature")
			gotBody, _ = io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":0,"data":{"bizStatus":"synced","ticketNo":"T-99"}}`))
		}))
		defer srv.Close()

		res := webhook.Deliver(context.Background(), webhook.DeliverRequest{
			URL:                 srv.URL,
			SignSecret:          secret,
			Payload:             map[string]any{"orderNo": "ORD123"},
			AllowPrivateNetwork: true,
		})
		if !res.Succeeded || res.HTTPCode != http.StatusOK {
			t.Fatalf("expected webhook success, got %+v", res)
		}
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write(gotBody)
		wantSig := hex.EncodeToString(mac.Sum(nil))
		if gotSig != wantSig {
			t.Fatalf("signature mismatch: got %q want %q", gotSig, wantSig)
		}
		if res.CallbackData["bizStatus"] != "synced" || res.CallbackData["ticketNo"] != "T-99" {
			t.Fatalf("unexpected callback data: %+v", res.CallbackData)
		}
	})

	t.Run("success plain text SUCCESS", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("SUCCESS"))
		}))
		defer srv.Close()

		res := webhook.Deliver(context.Background(), webhook.DeliverRequest{
			URL:                 srv.URL,
			Payload:             map[string]any{"orderNo": "ORD124"},
			AllowPrivateNetwork: true,
		})
		if !res.Succeeded {
			t.Fatalf("expected SUCCESS body to pass, got %+v", res)
		}
	})

	t.Run("reject fake 200 and redirects", func(t *testing.T) {
		fake200 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":500,"message":"downstream error"}`))
		}))
		defer fake200.Close()

		res := webhook.Deliver(context.Background(), webhook.DeliverRequest{
			URL:                 fake200.URL,
			Payload:             map[string]any{"orderNo": "ORD125"},
			AllowPrivateNetwork: true,
		})
		if res.Succeeded {
			t.Fatalf("expected non-zero code 200 to fail, got %+v", res)
		}

		redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, fake200.URL, http.StatusTemporaryRedirect)
		}))
		defer redir.Close()

		resRedir := webhook.Deliver(context.Background(), webhook.DeliverRequest{
			URL:                 redir.URL,
			Payload:             map[string]any{"orderNo": "ORD126"},
			AllowPrivateNetwork: true,
		})
		if resRedir.Succeeded {
			t.Fatalf("expected 307 redirect to be blocked, got %+v", resRedir)
		}
	})

	t.Run("ssrf guard blocks loopback private and metadata addresses", func(t *testing.T) {
		blocked := []string{
			"http://127.0.0.1:8080/cb",
			"http://localhost:8001/cb",
			"http://10.0.0.1/cb",
			"http://192.168.1.10/cb",
			"http://169.254.169.254/latest/meta-data",
		}
		for _, target := range blocked {
			res := webhook.Deliver(context.Background(), webhook.DeliverRequest{
				URL:                 target,
				Payload:             map[string]any{"orderNo": "ORD127"},
				AllowPrivateNetwork: false,
			})
			if res.Succeeded {
				t.Fatalf("expected ssrf guard to block %s", target)
			}
		}
	})
}

func TestPaymentCallbackSecretMaskingAndAdminHandler(t *testing.T) {
	if got := sharedmodel.MaskSignSecret("my-super-secret"); got != "my****et" || !sharedmodel.IsMaskedSignSecret(got) {
		t.Fatalf("unexpected masked secret: %q", got)
	}
	if got := sharedmodel.MaskSignSecret(""); got != "" {
		t.Fatalf("expected empty secret to remain empty, got %q", got)
	}

	gin.SetMode(gin.TestMode)
	srv := commerce.NewOrderServer(&stubAdminOrderService{
		setting: sharedmodel.PaymentCallbackSetting{
			Enabled:    true,
			NotifyURL:  "https://biz.example.com/hook",
			SignSecret: "my-super-secret",
		},
		order: adminmodel.AdminOrder{
			ID: 42, OrderNo: "ORD20260042", PayStatus: sharedmodel.OrderPayStatusPaid, FulfillStatus: sharedmodel.OrderFulfillStatusPending,
		},
	})
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(httpmw.ProductContextKey, httpmw.ProductContext{ID: 1, Key: "demo", QueueMode: "shared"})
		c.Next()
	})
	router.GET("/admin/v1/product-settings/payment-callback", srv.GetPaymentCallbackSetting)
	router.POST("/admin/v1/orders/:id/retry-fulfill", srv.RetryFulfill)

	req := httptest.NewRequest(http.MethodGet, "/admin/v1/product-settings/payment-callback", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data struct {
			SignSecret    string `json:"signSecret"`
			HasSignSecret bool   `json:"hasSignSecret"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !env.Data.HasSignSecret || env.Data.SignSecret != "my****et" {
		t.Fatalf("expected masked signSecret, got %+v", env.Data)
	}

	reqRetry := httptest.NewRequest(http.MethodPost, "/admin/v1/orders/42/retry-fulfill", nil)
	recRetry := httptest.NewRecorder()
	router.ServeHTTP(recRetry, reqRetry)
	if recRetry.Code != http.StatusOK {
		t.Fatalf("expected retry-fulfill 200, got %d body=%s", recRetry.Code, recRetry.Body.String())
	}
}

type stubAdminOrderService struct {
	setting sharedmodel.PaymentCallbackSetting
	order   adminmodel.AdminOrder
}

func (s *stubAdminOrderService) ListOrders(_ context.Context, _ int, _ adminmodel.AdminOrderListFilter, _ adminmodel.Page) ([]adminmodel.AdminOrder, int, error) {
	return nil, 0, nil
}
func (s *stubAdminOrderService) GetOrderDetail(_ context.Context, _, _ int) (adminmodel.AdminOrder, error) {
	return s.order, nil
}
func (s *stubAdminOrderService) ListTempOrders(_ context.Context, _ int, _ adminmodel.AdminTempOrderListFilter, _ adminmodel.Page) ([]adminmodel.AdminTempOrder, int, error) {
	return nil, 0, nil
}
func (s *stubAdminOrderService) RefundOrder(_ context.Context, _ adminmodel.AdminOrderRefundInput) (adminmodel.AdminOrderRefund, error) {
	return adminmodel.AdminOrderRefund{}, nil
}
func (s *stubAdminOrderService) RetryFulfill(_ context.Context, _ int, _, _ string, _ int, _ string) (adminmodel.AdminOrder, error) {
	return s.order, nil
}
func (s *stubAdminOrderService) SyncTempOrderPay(_ context.Context, _ int, _, _ string, _ int, _ string) (adminmodel.AdminOrder, error) {
	return s.order, nil
}
func (s *stubAdminOrderService) ListRefunds(_ context.Context, _ int, _ adminmodel.AdminOrderRefundListFilter, _ adminmodel.Page) ([]adminmodel.AdminOrderRefund, int, error) {
	return nil, 0, nil
}
func (s *stubAdminOrderService) GetPaymentCallbackSetting(_ context.Context, _ int) (sharedmodel.PaymentCallbackSetting, error) {
	return s.setting, nil
}
func (s *stubAdminOrderService) SavePaymentCallbackSetting(_ context.Context, _ int, setting sharedmodel.PaymentCallbackSetting, _ int) (sharedmodel.PaymentCallbackSetting, error) {
	return setting, nil
}
func (s *stubAdminOrderService) ListCallbacks(_ context.Context, _ int, _ adminmodel.AdminOrderCallbackListFilter, _ adminmodel.Page) ([]adminmodel.AdminOrderCallback, int, error) {
	return nil, 0, nil
}
func (s *stubAdminOrderService) RetryCallback(_ context.Context, _ int, _, _ string, _ int, _ string) (adminmodel.AdminOrderCallback, error) {
	return adminmodel.AdminOrderCallback{}, nil
}

type recordingPublisher struct {
	events  []messaging.Event
	delayed []time.Duration
}

func (p *recordingPublisher) Publish(_ context.Context, event messaging.Event, _, _ string) error {
	p.events = append(p.events, event)
	return nil
}
func (p *recordingPublisher) PublishDelayed(_ context.Context, event messaging.Event, _, _ string, delay time.Duration) error {
	p.events = append(p.events, event)
	p.delayed = append(p.delayed, delay)
	return nil
}

type stubWorkerOrderStore struct {
	paidRes handlers.OrderPaidFulfillResult
	cbRes   handlers.OrderCallbackExecResult
}

func (s *stubWorkerOrderStore) FulfillPaidOrderIdempotent(_ context.Context, _ int, _, _ string, _ messaging.ProductOrderPaidPayload) (handlers.OrderPaidFulfillResult, error) {
	return s.paidRes, nil
}
func (s *stubWorkerOrderStore) ExecuteCallback(_ context.Context, _, _ int) (handlers.OrderCallbackExecResult, error) {
	return s.cbRes, nil
}

func TestWorkerOrderHandlersDispatchAndDelayedRetry(t *testing.T) {
	store := &stubWorkerOrderStore{
		paidRes: handlers.OrderPaidFulfillResult{CallbackID: 55, ProductKey: "demo", QueueMode: "shared"},
		cbRes: handlers.OrderCallbackExecResult{
			Succeeded:   false,
			ShouldRetry: true,
			RetryDelay:  30 * time.Second,
			ProductKey:  "demo",
			QueueMode:   "shared",
			HTTPCode:    502,
			FailCount:   1,
		},
	}
	pub := &recordingPublisher{}

	paidHandler := handlers.NewOrderPaidHandler(store, pub, nil)
	paidEvt, _ := messaging.NewProductEvent(messaging.EventProductOrderPaid, 1, "corr-1", messaging.ProductOrderPaidPayload{
		OrderID: 10, OrderNo: "ORD55", UserID: 2,
	})
	if err := paidHandler.Handle(context.Background(), paidEvt); err != nil {
		t.Fatalf("OrderPaidHandler failed: %v", err)
	}
	if len(pub.events) != 1 || pub.events[0].Type != messaging.EventProductOrderCallbackRequested {
		t.Fatalf("expected callback requested event, got %+v", pub.events)
	}

	cbHandler := handlers.NewOrderCallbackHandler(store, pub, nil)
	cbEvt, _ := messaging.NewProductEvent(messaging.EventProductOrderCallbackRequested, 1, "corr-1", messaging.ProductOrderCallbackPayload{
		CallbackID: 55, OrderNo: "ORD55", EventType: 1,
	})
	if err := cbHandler.Handle(context.Background(), cbEvt); err != nil {
		t.Fatalf("OrderCallbackHandler failed: %v", err)
	}
	if len(pub.delayed) != 1 || pub.delayed[0] != 30*time.Second {
		t.Fatalf("expected 30s delayed retry scheduled, got %+v", pub.delayed)
	}
}

func TestPayGatewayRegistryAndCouponFreeGateway(t *testing.T) {
	reg := paygateway.DefaultRegistry()
	gw, err := reg.Get(sharedmodel.PayChannelCoupon)
	if err != nil {
		t.Fatalf("expected coupon gateway registered, got %v", err)
	}
	intent, err := gw.InitiatePay(context.Background(), paygateway.PayRequest{
		OrderNo:      "ORD_FREE_001",
		UserID:       1,
		PayableCents: 0,
	})
	if err != nil || !intent.Paid || intent.Channel != sharedmodel.PayChannelCoupon {
		t.Fatalf("expected 0-cent coupon pay to succeed, got %+v err=%v", intent, err)
	}
	if _, err := gw.InitiatePay(context.Background(), paygateway.PayRequest{
		OrderNo:      "ORD_NONZERO_001",
		UserID:       1,
		PayableCents: 100,
	}); err == nil {
		t.Fatal("expected non-zero payable amount to be rejected by coupon gateway")
	}
	ref, err := gw.InitiateRefund(context.Background(), paygateway.RefundRequest{
		RefundNo:    "REF_FREE_001",
		OrderNo:     "ORD_FREE_001",
		RefundCents: 0,
	})
	if err != nil || !ref.Succeeded {
		t.Fatalf("expected 0-cent coupon refund to succeed, got %+v err=%v", ref, err)
	}
	if _, err := reg.Get(999); err == nil {
		t.Fatal("expected unregistered channel 999 to return error")
	}
}
