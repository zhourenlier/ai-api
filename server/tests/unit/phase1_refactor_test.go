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
	sharedmodel "project.com/model"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	"project.com/pkg/redisx"
	"project.com/services/admin/api/v1/commerce"
	"project.com/services/admin/api/v1/httpkit"
	adminmodel "project.com/services/admin/model"
)

type stubCouponService struct{}

func (stubCouponService) List(context.Context, int, adminmodel.CouponListFilter, adminmodel.Page) ([]adminmodel.Coupon, int, error) {
	return nil, 0, nil
}
func (stubCouponService) GetByID(context.Context, int, int) (adminmodel.Coupon, error) {
	return adminmodel.Coupon{}, nil
}
func (stubCouponService) Create(context.Context, int, adminmodel.CouponUpsertInput) (adminmodel.Coupon, error) {
	return adminmodel.Coupon{ID: 77, Code: "VIP77", Name: "回归测试券"}, nil
}
func (stubCouponService) Update(context.Context, int, int, adminmodel.CouponUpsertInput) (adminmodel.Coupon, error) {
	return adminmodel.Coupon{}, nil
}
func (stubCouponService) Delete(context.Context, int, int) error { return nil }
func (stubCouponService) GrantToUser(context.Context, int, int, int) (adminmodel.UserCoupon, error) {
	return adminmodel.UserCoupon{}, nil
}
func (stubCouponService) ListUserCoupons(context.Context, int, adminmodel.UserCouponListFilter, adminmodel.Page) ([]adminmodel.UserCoupon, int, error) {
	return nil, 0, nil
}
func (stubCouponService) RevokeUserCoupon(context.Context, int, int) error { return nil }
func (stubCouponService) ListUsages(context.Context, int, adminmodel.CouponUsageListFilter, adminmodel.Page) ([]adminmodel.CouponUsage, int, error) {
	return nil, 0, nil
}

// TestCommerceCreateWritesAdminAuditTargetIDKey 验证商业化创建接口将新建主键写入审计中间件读取的 admin_audit_target_id 键（internal 审计中间件本身受 Go internal 规则限制无法在此引用）。
func TestCommerceCreateWritesAdminAuditTargetIDKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	couponSrv := commerce.NewCouponServer(stubCouponService{})
	var capturedTargetID string

	router := requestIDRouter()
	router.POST(
		"/admin/v1/coupons",
		func(ctx *gin.Context) {
			ctx.Set(httpmw.ProductContextKey, httpmw.ProductContext{ID: 10, Key: "test"})
			ctx.Next()
			if raw, ok := ctx.Get("admin_audit_target_id"); ok {
				capturedTargetID, _ = raw.(string)
			}
		},
		couponSrv.Create,
	)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/v1/coupons", bytes.NewBufferString(`{"code":"VIP77","name":"回归测试券"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201, body=%s", rec.Code, rec.Body.String())
	}
	if capturedTargetID != "77" {
		t.Fatalf("captured admin_audit_target_id = %q, want 77", capturedTargetID)
	}
}

func TestAdminHttpkitAuditKeyAndErrorMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)
	if httpkit.AuditTargetIDKey != "admin_audit_target_id" {
		t.Fatalf("AuditTargetIDKey = %q, want admin_audit_target_id", httpkit.AuditTargetIDKey)
	}
	if httpkit.PermissionContextKey != "admin_permission" {
		t.Fatalf("PermissionContextKey = %q, want admin_permission", httpkit.PermissionContextKey)
	}

	router := requestIDRouter()
	router.GET("/unavailable", func(ctx *gin.Context) {
		httpkit.WriteError(ctx, adminmodel.NewError(adminmodel.ErrorUnavailable, "SERVICE_UNAVAILABLE", "下游暂不可用"))
	})
	router.GET("/precision", func(ctx *gin.Context) {
		httpkit.WritePointBindError(ctx, sharedmodel.ErrInvalidPointsPrecision)
	})
	router.GET("/audit-target", func(ctx *gin.Context) {
		httpkit.SetAuditTargetID(ctx, 42)
		val, _ := ctx.Get("admin_audit_target_id")
		httpx.Success(ctx, map[string]any{"targetId": val}, "ok")
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/unavailable", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("ErrorUnavailable status = %d, want 503", rec.Code)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/precision", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ErrInvalidPointsPrecision status = %d, want 400", rec.Code)
	}
	var env httpx.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Code != "INVALID_POINTS_PRECISION" {
		t.Fatalf("code = %q, want INVALID_POINTS_PRECISION", env.Code)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/audit-target", nil))
	if rec.Code != http.StatusOK || !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("unexpected audit-target response: %d %s", rec.Code, rec.Body.String())
	}
}

func TestHttpxBindAndHttpmwRequireContext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := requestIDRouter()
	router.GET("/items/:id", func(ctx *gin.Context) {
		p, ps := httpx.ParsePage(ctx)
		id := httpx.ParsePathID(ctx)
		optInt, err := httpx.ParseOptNonNegativeInt(ctx.Query("status"))
		if err != nil {
			httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "bad status")
			return
		}
		httpx.Success(ctx, map[string]any{
			"id":        id,
			"page":      p,
			"pageSize":  ps,
			"requestId": httpx.RequestID(ctx),
			"status":    optInt,
		}, "ok")
	})
	router.GET("/require-product", func(ctx *gin.Context) {
		if _, ok := httpmw.RequireProductContext(ctx); !ok {
			return
		}
		httpx.Success(ctx, nil, "ok")
	})
	router.GET("/require-user-msg", func(ctx *gin.Context) {
		if _, ok := httpmw.RequireUserPrincipalWithMessage(ctx, "请先登录后再操作"); !ok {
			return
		}
		httpx.Success(ctx, nil, "ok")
	})
	router.GET("/require-user", func(ctx *gin.Context) {
		if _, ok := httpmw.RequireUserPrincipal(ctx); !ok {
			return
		}
		httpx.Success(ctx, nil, "ok")
	})
	router.GET("/positive/:id", func(ctx *gin.Context) {
		id, ok := httpx.RequirePositivePathID(ctx, "INVALID_ID", "id 参数必须为正整数")
		if !ok {
			return
		}
		httpx.Success(ctx, map[string]int{"id": id}, "ok")
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/items/99?page=3&pageSize=200&status=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var pageEnv struct {
		Data struct {
			ID       int `json:"id"`
			Page     int `json:"page"`
			PageSize int `json:"pageSize"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &pageEnv); err != nil {
		t.Fatal(err)
	}
	if pageEnv.Data.ID != 99 || pageEnv.Data.Page != 3 || pageEnv.Data.PageSize != 100 {
		t.Fatalf("parsed = %+v, want id=99 page=3 pageSize=100", pageEnv.Data)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/require-product", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing product status = %d, want 400", rec.Code)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/require-user", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing user status = %d, want 401", rec.Code)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/require-user-msg", nil))
	var msgEnv httpx.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &msgEnv); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusUnauthorized || msgEnv.Message != "请先登录后再操作" {
		t.Fatalf("custom message status=%d message=%q", rec.Code, msgEnv.Message)
	}

	for _, badID := range []string{"0", "-5", "abc"} {
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/positive/"+badID, nil))
		var idEnv httpx.Response
		if err := json.Unmarshal(rec.Body.Bytes(), &idEnv); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusBadRequest || idEnv.Code != "INVALID_ID" || idEnv.Message != "id 参数必须为正整数" {
			t.Fatalf("badID=%s got status=%d code=%q msg=%q", badID, rec.Code, idEnv.Code, idEnv.Message)
		}
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/positive/18", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("positive id status = %d, want 200", rec.Code)
	}
}

func TestRedisxCacheDeleteDetachedNilSafe(t *testing.T) {
	var nilCache *redisx.Cache
	if err := nilCache.DeleteDetached(context.Background(), time.Second, "k1"); err != nil {
		t.Fatalf("nil cache DeleteDetached returned error: %v", err)
	}
}
