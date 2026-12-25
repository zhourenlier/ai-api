package unit

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	sharedmodel "project.com/model"
	adminapi "project.com/services/admin/api"
	adminv1 "project.com/services/admin/api/v1"
	adminmodel "project.com/services/admin/model"
	clientapi "project.com/services/api/api"
	clientv1 "project.com/services/api/api/v1"
	clientmodel "project.com/services/api/model"
	"project.com/services/common"
)

type stubAdminPlanService struct {
	created adminmodel.Plan
	deleted bool
}

func (s *stubAdminPlanService) ListByType(_ context.Context, _, _ int, _ adminmodel.PlanListFilter, _ adminmodel.Page) ([]adminmodel.Plan, int, error) {
	if s.deleted || s.created.ID == 0 {
		return []adminmodel.Plan{}, 0, nil
	}
	return []adminmodel.Plan{s.created}, 1, nil
}

func (s *stubAdminPlanService) GetByIDAndType(_ context.Context, _, planID, planType int) (adminmodel.Plan, error) {
	if s.deleted || s.created.ID != planID || s.created.PlanType != planType {
		return adminmodel.Plan{}, adminmodel.NewError(adminmodel.ErrorNotFound, "PLAN_NOT_FOUND", "套餐不存在或已删除")
	}
	return s.created, nil
}

func (s *stubAdminPlanService) Create(_ context.Context, _ int, input adminmodel.PlanCreateInput) (adminmodel.Plan, error) {
	now := time.Now().UTC()
	s.deleted = false
	s.created = adminmodel.Plan{
		ID:                 1,
		PlanType:           input.PlanType,
		Code:               input.Code,
		Name:               input.Name,
		Currency:           sharedmodel.PlanDefaultCurrency,
		PriceCents:         input.PriceCents,
		OriginalPriceCents: input.OriginalPriceCents,
		Status:             sharedmodel.PlanStatusEnabled,
		SortOrder:          sharedmodel.PlanDefaultSortOrder,
		PaymentConfig:      input.PaymentConfig,
		MembershipInfo:     input.MembershipInfo,
		PointsInfo:         input.PointsInfo,
		Params:             input.Params,
		Remark:             input.Remark,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	return s.created, nil
}

func (s *stubAdminPlanService) Update(_ context.Context, _, planID, planType int, _ adminmodel.PlanUpdateInput) (adminmodel.Plan, error) {
	return s.GetByIDAndType(context.Background(), 1, planID, planType)
}

func (s *stubAdminPlanService) Delete(_ context.Context, _, planID, planType int) error {
	if _, err := s.GetByIDAndType(context.Background(), 1, planID, planType); err != nil {
		return err
	}
	s.deleted = true
	return nil
}

type stubClientPlanService struct {
	source *stubAdminPlanService
}

func (s *stubClientPlanService) ListByType(_ context.Context, _ clientmodel.ProductTarget, planType int) ([]clientmodel.ClientPlan, error) {
	if !sharedmodel.IsValidPlanType(planType) {
		return nil, clientmodel.NewError(clientmodel.ErrorInvalid, "INVALID_PLAN_TYPE", "不支持的套餐类型")
	}
	if s.source.deleted || s.source.created.ID == 0 || s.source.created.PlanType != planType {
		return []clientmodel.ClientPlan{}, nil
	}
	p := s.source.created
	return []clientmodel.ClientPlan{{
		ID:                 p.ID,
		PlanType:           p.PlanType,
		Code:               p.Code,
		Name:               p.Name,
		Currency:           p.Currency,
		PriceCents:         p.PriceCents,
		OriginalPriceCents: p.OriginalPriceCents,
		SortOrder:          p.SortOrder,
		PaymentConfig: clientmodel.ClientPlanPaymentConfig{
			IOSProductID:     p.PaymentConfig.IOSProductID,
			AndroidProductID: p.PaymentConfig.AndroidProductID,
			AutoRenew:        p.PaymentConfig.AutoRenew,
		},
		MembershipInfo: p.MembershipInfo,
		PointsInfo:     p.PointsInfo,
		Params:         p.Params,
	}}, nil
}

func (s *stubClientPlanService) GetByID(_ context.Context, _ clientmodel.ProductTarget, planID int) (clientmodel.ClientPlan, error) {
	if s.source.deleted || s.source.created.ID != planID {
		return clientmodel.ClientPlan{}, clientmodel.NewError(clientmodel.ErrorNotFound, "PLAN_NOT_FOUND", "套餐不存在或已下架")
	}
	items, err := s.ListByType(context.Background(), clientmodel.ProductTarget{ID: 1}, s.source.created.PlanType)
	if err != nil || len(items) == 0 {
		return clientmodel.ClientPlan{}, clientmodel.NewError(clientmodel.ErrorNotFound, "PLAN_NOT_FOUND", "套餐不存在或已下架")
	}
	return items[0], nil
}

func TestSharedPlanModelValidation(t *testing.T) {
	if !sharedmodel.IsValidPlanType(sharedmodel.PlanTypeMembership) || !sharedmodel.IsValidPlanType(sharedmodel.PlanTypePoints) {
		t.Fatalf("expected membership and points plan types to be valid")
	}
	if sharedmodel.IsValidPlanType(3) {
		t.Fatalf("unexpectedly accepted unimplemented plan type 3")
	}
	if err := sharedmodel.ValidatePlanPricing(1990, 990); err == nil {
		t.Fatalf("expected original_price_cents < price_cents to fail")
	}
	if err := sharedmodel.ValidatePlanPricing(1990, 0); err != nil {
		t.Fatalf("expected original_price_cents=0 to be allowed: %v", err)
	}
	info, err := sharedmodel.NormalizeMembershipPlanInfo(sharedmodel.MembershipPlanInfo{
		DurationUnit:  "lifetime",
		DurationValue: 99,
		BonusPoints:   500,
	})
	if err != nil || info.Level != 1 || info.DurationValue != 0 || info.BonusPoints != 500 {
		t.Fatalf("unexpected normalized lifetime membership info: %+v err=%v", info, err)
	}
	if _, err := sharedmodel.NormalizePointsPlanInfo(sharedmodel.PointsPlanInfo{Points: 0}); err == nil {
		t.Fatalf("expected points <= 0 to fail")
	}
	oversized := map[string]any{"blob": strings.Repeat("a", sharedmodel.PlanMaxParamsBytes+10)}
	if _, err := sharedmodel.NormalizePlanParams(oversized); err == nil {
		t.Fatalf("expected oversized params to fail")
	}
}

func TestAdminAndClientPlanHTTPContracts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	adminSvc := &stubAdminPlanService{}
	clientSvc := &stubClientPlanService{source: adminSvc}

	adminEngine := gin.New()
	adminapi.RegisterRoutes(adminEngine, common.NewHealth(&conf.Configs{Server: conf.Server{Service: "admin"}}), &adminv1.Servers{
		Plan: adminv1.NewPlanServer(adminSvc),
	}, adminapi.RouteMiddlewares{
		Authenticate: func(c *gin.Context) { c.Next() },
		Authorize:    func(string) gin.HandlerFunc { return func(c *gin.Context) { c.Next() } },
		Audit:        func(string, string, string) gin.HandlerFunc { return func(c *gin.Context) { c.Next() } },
		ResolveProduct: func(c *gin.Context) {
			c.Set(common.ProductContextKey, common.ProductContext{ID: 1, Key: "test"})
			c.Next()
		},
	})

	createBody := `{
		"code": "vip_month",
		"name": "月度会员",
		"priceCents": 1990,
		"originalPriceCents": 2990,
		"paymentConfig": {
			"wechatMchId": "wx_secret_mch_001",
			"alipayMchId": "ali_secret_mch_001",
			"iosProductId": "com.demo.vip.month"
		},
		"planInfo": {
			"level": 1,
			"durationUnit": "month",
			"durationValue": 1,
			"bonusPoints": 100
		},
		"remark": "内部运营备注-不可暴露"
	}`
	req := httptest.NewRequest(http.MethodPost, "/admin/v1/membership-plans", bytes.NewBufferString(createBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	adminEngine.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create membership plan failed: status=%d body=%s", rec.Code, rec.Body.String())
	}

	crossReq := httptest.NewRequest(http.MethodGet, "/admin/v1/points-plans/1", nil)
	crossRec := httptest.NewRecorder()
	adminEngine.ServeHTTP(crossRec, crossReq)
	if crossRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-type plan get, got %d body=%s", crossRec.Code, crossRec.Body.String())
	}

	clientEngine := gin.New()
	clientapi.RegisterRoutes(clientEngine, common.NewHealth(&conf.Configs{Server: conf.Server{Service: "api"}}), &clientv1.Servers{
		Plan: clientv1.NewPlanServer(clientSvc),
	}, clientapi.RouteMiddlewares{
		ResolveProduct: func(c *gin.Context) {
			c.Set(common.ProductContextKey, common.ProductContext{ID: 1, Key: "test"})
			c.Next()
		},
	})

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/plans?type=1", nil)
	listRec := httptest.NewRecorder()
	clientEngine.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("client list plans failed: status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	rawBody := listRec.Body.String()
	if strings.Contains(rawBody, "wx_secret_mch_001") || strings.Contains(rawBody, "ali_secret_mch_001") || strings.Contains(rawBody, "内部运营备注") {
		t.Fatalf("client plan response leaked sensitive merchant or remark: %s", rawBody)
	}
	if !strings.Contains(rawBody, "com.demo.vip.month") {
		t.Fatalf("expected iosProductId in client plan response: %s", rawBody)
	}

	badTypeReq := httptest.NewRequest(http.MethodGet, "/api/v1/plans?type=99", nil)
	badTypeRec := httptest.NewRecorder()
	clientEngine.ServeHTTP(badTypeRec, badTypeReq)
	if badTypeRec.Code != http.StatusBadRequest || !strings.Contains(badTypeRec.Body.String(), "INVALID_PLAN_TYPE") {
		t.Fatalf("expected 400 INVALID_PLAN_TYPE, got %d body=%s", badTypeRec.Code, badTypeRec.Body.String())
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/admin/v1/membership-plans/1", nil)
	delRec := httptest.NewRecorder()
	adminEngine.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("soft delete membership plan failed: status=%d body=%s", delRec.Code, delRec.Body.String())
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/v1/plans/1", nil)
	detailRec := httptest.NewRecorder()
	clientEngine.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after soft delete, got %d body=%s", detailRec.Code, detailRec.Body.String())
	}
}
