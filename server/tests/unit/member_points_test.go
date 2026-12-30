package unit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	productdata "project.com/data/product"
	pointdata "project.com/data/product/point"
	sharedmodel "project.com/model"
	"project.com/pkg/httpmw"
	"project.com/pkg/messaging"
	adminv1 "project.com/services/admin/api/v1"
	admincommerce "project.com/services/admin/api/v1/commerce"
	adminmodel "project.com/services/admin/model"
	apiv1 "project.com/services/api/api/v1"
	apimodel "project.com/services/api/model"
	"project.com/services/worker/consumer"
	"project.com/services/worker/consumer/handlers"
)

func TestPointAmountDecimalPrecisionZeroDriftAndBounds(t *testing.T) {
	cases := []struct {
		raw      string
		expected int64
		outJSON  string
	}{
		{raw: `100`, expected: 10000, outJSON: `100`},
		{raw: `"100.00"`, expected: 10000, outJSON: `100`},
		{raw: `12.5`, expected: 1250, outJSON: `12.5`},
		{raw: `"12.50"`, expected: 1250, outJSON: `12.5`},
		{raw: `0.01`, expected: 1, outJSON: `0.01`},
		{raw: `"0.05"`, expected: 5, outJSON: `0.05`},
		{raw: `".25"`, expected: 25, outJSON: `0.25`},
		{raw: `"+19.99"`, expected: 1999, outJSON: `19.99`},
		{raw: `0`, expected: 0, outJSON: `0`},
		{raw: `null`, expected: 0, outJSON: `0`},
		{raw: `90000000000000`, expected: sharedmodel.MaxPointCenti, outJSON: `90000000000000`},
	}
	for _, tc := range cases {
		var p sharedmodel.PointAmount
		if err := json.Unmarshal([]byte(tc.raw), &p); err != nil {
			t.Fatalf("unmarshal %s failed: %v", tc.raw, err)
		}
		if p.Centi() != tc.expected {
			t.Fatalf("raw=%s centi=%d want=%d", tc.raw, p.Centi(), tc.expected)
		}
		encoded, err := json.Marshal(p)
		if err != nil {
			t.Fatalf("marshal %v failed: %v", p, err)
		}
		if string(encoded) != tc.outJSON {
			t.Fatalf("raw=%s marshal=%s want=%s", tc.raw, string(encoded), tc.outJSON)
		}
	}

	// 经典浮点陷阱 0.1 + 0.2 == 0.3 与 1000 次 0.01 累加零误差验证
	var a, b sharedmodel.PointAmount
	_ = json.Unmarshal([]byte(`0.1`), &a)
	_ = json.Unmarshal([]byte(`0.2`), &b)
	sum := sharedmodel.PointAmountFromCenti(a.Centi() + b.Centi())
	if sum.String() != "0.3" || sum.Centi() != 30 {
		t.Fatalf("0.1 + 0.2 drift: got %s (%d)", sum.String(), sum.Centi())
	}
	var acc int64
	for i := 0; i < 1000; i++ {
		acc += 1
	}
	if sharedmodel.PointAmountFromCenti(acc).String() != "10" {
		t.Fatalf("expected 1000 * 0.01 == 10, got %s", sharedmodel.PointAmountFromCenti(acc).String())
	}

	// 非法精度、负数、超上限与非法格式拦截
	rejectCases := []struct {
		raw     string
		wantErr error
	}{
		{raw: `12.345`, wantErr: sharedmodel.ErrInvalidPointsPrecision},
		{raw: `"0.001"`, wantErr: sharedmodel.ErrInvalidPointsPrecision},
		{raw: `-0.01`, wantErr: sharedmodel.ErrPointsOutOfRange},
		{raw: `"-100"`, wantErr: sharedmodel.ErrPointsOutOfRange},
		{raw: `90000000000000.01`, wantErr: sharedmodel.ErrPointsOutOfRange},
		{raw: `"1e2"`, wantErr: sharedmodel.ErrInvalidPointsFormat},
		{raw: `"12.3.4"`, wantErr: sharedmodel.ErrInvalidPointsFormat},
		{raw: `"abc"`, wantErr: sharedmodel.ErrInvalidPointsFormat},
		{raw: `""`, wantErr: sharedmodel.ErrInvalidPointsFormat},
	}
	for _, rc := range rejectCases {
		var bad sharedmodel.PointAmount
		err := json.Unmarshal([]byte(rc.raw), &bad)
		if !errors.Is(err, rc.wantErr) {
			t.Fatalf("raw=%s expected %v, got %v", rc.raw, rc.wantErr, err)
		}
	}
}

func TestPlanPointsBackwardCompatibilityAndSumOverflowGuard(t *testing.T) {
	// 1. 存量整数套餐 JSONB 零迁移无损读取（bonus_expire_days 缺省时跟随 expire_days）
	legacyRaw := map[string]any{"points": 100, "bonus_points": 20, "expire_days": 30}
	legacyInfo, err := sharedmodel.DecodePointsPlanInfo(legacyRaw)
	if err != nil || legacyInfo.Points.Centi() != 10000 || legacyInfo.BonusPoints.Centi() != 2000 || legacyInfo.ExpireDays != 30 || legacyInfo.EffectiveBonusExpireDays() != 30 {
		t.Fatalf("decode legacy integer plan_info failed: info=%+v err=%v", legacyInfo, err)
	}

	// 1.1 买永久分 + 送 7 天临时分独立有效期配置往返
	sevenDays := 7
	dualPlan := sharedmodel.PointsPlanInfo{
		Points:          sharedmodel.PointAmountFromCenti(10000),
		BonusPoints:     sharedmodel.PointAmountFromCenti(2050),
		ExpireDays:      0,
		BonusExpireDays: &sevenDays,
	}
	dualMap, err := sharedmodel.MarshalPlanInfo(dualPlan)
	if err != nil {
		t.Fatalf("MarshalPlanInfo dual failed: %v", err)
	}
	decodedDual, err := sharedmodel.DecodePointsPlanInfo(dualMap)
	if err != nil || decodedDual.ExpireDays != 0 || decodedDual.EffectiveBonusExpireDays() != 7 {
		t.Fatalf("decode dual PointsPlanInfo failed: %+v err=%v", decodedDual, err)
	}
	negDays := -1
	if _, err := sharedmodel.NormalizePointsPlanInfo(sharedmodel.PointsPlanInfo{
		Points: sharedmodel.PointAmountFromCenti(100), ExpireDays: 0, BonusExpireDays: &negDays,
	}); err == nil {
		t.Fatalf("expected error for negative bonus_expire_days")
	}

	// 2. 2 位小数积分套餐与会员赠分序列化往返
	decPlan := sharedmodel.PointsPlanInfo{
		Points:      sharedmodel.PointAmountFromCenti(9995),
		BonusPoints: sharedmodel.PointAmountFromCenti(1005),
		ExpireDays:  0,
	}
	storedMap, err := sharedmodel.MarshalPlanInfo(decPlan)
	if err != nil {
		t.Fatalf("MarshalPlanInfo failed: %v", err)
	}
	decodedDec, err := sharedmodel.DecodePointsPlanInfo(storedMap)
	if err != nil || decodedDec.Points.String() != "99.95" || decodedDec.BonusPoints.String() != "10.05" {
		t.Fatalf("roundtrip decimal PointsPlanInfo failed: %+v err=%v", decodedDec, err)
	}

	memPlan := sharedmodel.MembershipPlanInfo{
		Version:       2,
		Level:         1,
		DurationUnit:  sharedmodel.PlanDurationUnitMonth,
		DurationValue: 1,
		BonusPoints:   sharedmodel.PointAmountFromCenti(1888),
	}
	memMap, err := sharedmodel.MarshalPlanInfo(memPlan)
	if err != nil {
		t.Fatalf("MarshalPlanInfo membership failed: %v", err)
	}
	decodedMem, err := sharedmodel.DecodeMembershipPlanInfo(memMap)
	if err != nil || decodedMem.BonusPoints.String() != "18.88" {
		t.Fatalf("roundtrip decimal MembershipPlanInfo failed: %+v err=%v", decodedMem, err)
	}

	// 3. 基础积分 + 赠送积分总和超 MaxPointCenti 拦截
	_, overflowErr := sharedmodel.NormalizePointsPlanInfo(sharedmodel.PointsPlanInfo{
		Points:      sharedmodel.PointAmountFromCenti(sharedmodel.MaxPointCenti),
		BonusPoints: sharedmodel.PointAmountFromCenti(1),
		ExpireDays:  7,
	})
	if overflowErr == nil {
		t.Fatalf("expected sum > MaxPointCenti to be rejected")
	}
}

func TestComputeActivityGrantAllScenarios(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	curExp := now.AddDate(0, 0, 5)

	// 1. 未过期正常累加并受 100.00 上限截断（99.25 + 2.50 -> 实加 0.75 至 100.00），顺延 30 天
	expiredOld, actualAdd, newBal, newExp := sharedmodel.ComputeActivityGrant(
		9925, &curExp, 250, 10000, 30, now,
	)
	if expiredOld != 0 || actualAdd != 75 || newBal != 10000 || !newExp.Equal(now.AddDate(0, 0, 30)) {
		t.Fatalf("cap grant mismatch: expired=%d actual=%d bal=%d exp=%v", expiredOld, actualAdd, newBal, newExp)
	}

	// 2. 已达上限（100.00）：实际入账 0，绝不刷新延长有效期
	_, actualZero, balZero, expZero := sharedmodel.ComputeActivityGrant(
		10000, &curExp, 500, 10000, 30, now,
	)
	if actualZero != 0 || balZero != 10000 || !expZero.Equal(curExp) {
		t.Fatalf("at-cap grant should not extend expiry: actual=%d bal=%d exp=%v", actualZero, balZero, expZero)
	}

	// 3. 后台下调上限低于用户当前未过期余额（当前 80.00，新上限 50.00）：入账 0、不倒扣既有余额、不刷新有效期
	_, actualLowered, balLowered, expLowered := sharedmodel.ComputeActivityGrant(
		8000, &curExp, 1000, 5000, 30, now,
	)
	if actualLowered != 0 || balLowered != 8000 || !expLowered.Equal(curExp) {
		t.Fatalf("lowered cap should keep 8000 without extending: actual=%d bal=%d exp=%v", actualLowered, balLowered, expLowered)
	}

	// 4. 旧活动积分已过期（50.00）：先返回 expiredOld=5000 供记失效流水清零，再从 0 入账 12.50（防过期废分复活）
	pastExp := now.Add(-time.Minute)
	expiredOld, actualAdd, newBal, newExp = sharedmodel.ComputeActivityGrant(
		5000, &pastExp, 1250, 10000, 15, now,
	)
	if expiredOld != 5000 || actualAdd != 1250 || newBal != 1250 || !newExp.Equal(now.AddDate(0, 0, 15)) {
		t.Fatalf("expired reset mismatch: expired=%d actual=%d bal=%d exp=%v", expiredOld, actualAdd, newBal, newExp)
	}

	// 5. 活动上限设为 0（关闭活动发分）：任何发放均入账 0
	_, actualDisabled, balDisabled, _ := sharedmodel.ComputeActivityGrant(
		0, nil, 1000, 0, 30, now,
	)
	if actualDisabled != 0 || balDisabled != 0 {
		t.Fatalf("maxCenti=0 should grant 0: actual=%d bal=%d", actualDisabled, balDisabled)
	}

	// 6. 原未过期时间比本次刷新候选时间更晚（例如原剩 60 天，当前规则 7 天）：绝不缩短既有更长有效期
	farExp := now.AddDate(0, 0, 60)
	_, actualFar, balFar, expFar := sharedmodel.ComputeActivityGrant(
		1000, &farExp, 500, 10000, 7, now,
	)
	if actualFar != 500 || balFar != 1500 || !expFar.Equal(farExp) {
		t.Fatalf("should preserve longer existing expiry: actual=%d bal=%d exp=%v", actualFar, balFar, expFar)
	}
}

func TestPointsSettingNormalizeAndValidation(t *testing.T) {
	def := sharedmodel.DefaultPointsSetting()
	if def.ActivityMaxPoints.Centi() != 100000 || def.ActivityExpireDays != 30 {
		t.Fatalf("unexpected default points setting: %+v", def)
	}
	if msg := sharedmodel.ValidatePointsSetting(sharedmodel.PointsSetting{
		ActivityMaxPoints:  0,
		ActivityExpireDays: 1,
	}); msg != "" {
		t.Fatalf("expected 0 max points + 1 day to be valid, got %q", msg)
	}
	if msg := sharedmodel.ValidatePointsSetting(sharedmodel.PointsSetting{
		ActivityMaxPoints:  -1,
		ActivityExpireDays: 30,
	}); msg == "" {
		t.Fatalf("expected negative max points to fail validation")
	}
	if msg := sharedmodel.ValidatePointsSetting(sharedmodel.PointsSetting{
		ActivityMaxPoints:  100,
		ActivityExpireDays: 3651,
	}); msg == "" {
		t.Fatalf("expected expire_days > 3650 to fail validation")
	}
}

func TestYearlyPartitionWindowsAndPointsQueueTopology(t *testing.T) {
	loc := productdata.ResolvePartitionLocation("Asia/Shanghai")
	now := time.Date(2026, 12, 29, 16, 0, 0, 0, loc)
	windows, err := productdata.BuildYearlyPartitionWindows(productdata.TableUserPointLogs, loc, now, productdata.DefaultPartitionAheadYears)
	if err != nil {
		t.Fatalf("BuildYearlyPartitionWindows failed: %v", err)
	}
	if len(windows) != 2 || windows[0].PartitionName != "user_point_logs_2026" || windows[1].PartitionName != "user_point_logs_2027" {
		t.Fatalf("unexpected yearly windows: %+v", windows)
	}
	if !windows[0].EndAt.Equal(windows[1].StartAt) {
		t.Fatalf("yearly windows must be contiguous: 2026 end=%v vs 2027 start=%v", windows[0].EndAt, windows[1].StartAt)
	}
	if tbl, err := pointdata.YearlyPointLogTableName(2026); err != nil || tbl != "user_point_logs_2026" {
		t.Fatalf("expected valid YearlyPointLogTableName, got %q err=%v", tbl, err)
	}
	for _, badYear := range []int{0, 1999, 10000, -2026} {
		if _, err := pointdata.YearlyPointLogTableName(badYear); err == nil {
			t.Fatalf("expected invalid year %d to be rejected", badYear)
		}
	}
	var hk conf.HousekeepingTasks
	if !hk.ProcessedMessages.IsEnabled() || !hk.PointExpiration.IsEnabled() {
		t.Fatalf("expected processed_messages and point_expiration housekeeping tasks enabled by default")
	}

	topo := messaging.BuildTopology(conf.RabbitMQ{Prefix: "demo"})
	spec, ok := topo.QueueByName(messaging.DomainPoints)
	if !ok || spec.WorkQueue != "demo.points.worker" || spec.RetryQueue != "demo.points.worker.retry" || spec.DeadQueue != "demo.points.worker.dead" || spec.BindingKey != "points.shared.#" {
		t.Fatalf("unexpected points queue spec: %+v", spec)
	}
	rk, err := messaging.BuildRoutingKey(messaging.EventPointsOperationRequested, messaging.QueueModeShared, "test")
	if err != nil || rk != "points.shared.test.operation.requested" {
		t.Fatalf("unexpected shared points routing key: rk=%q err=%v", rk, err)
	}
	rkDed, err := messaging.BuildRoutingKey(messaging.EventPointsOperationRequested, messaging.QueueModeDedicated, "vip_app")
	if err != nil || rkDed != "points.dedicated.vip_app.operation.requested" {
		t.Fatalf("unexpected dedicated points routing key: rk=%q err=%v", rkDed, err)
	}
}

type stubClientPointService struct {
	summary apimodel.ClientPointSummary
	logs    []apimodel.ClientPointLogItem
	opBrief apimodel.PointOpBrief
	err     error
}

func (s *stubClientPointService) GetMySummary(_ context.Context, _ apimodel.ProductTarget, _ int) (apimodel.ClientPointSummary, error) {
	return s.summary, s.err
}

func (s *stubClientPointService) ListMyLogs(_ context.Context, _ apimodel.ProductTarget, _ int, _ apimodel.ClientPointLogFilter) (apimodel.ClientPointLogPage, error) {
	return apimodel.ClientPointLogPage{Items: s.logs, Total: len(s.logs), ResolvedYear: 2026}, s.err
}

func (s *stubClientPointService) Deduct(_ context.Context, _ apimodel.ProductTarget, _ apimodel.PointDeductInput) (apimodel.PointOpBrief, error) {
	return s.opBrief, s.err
}

func (s *stubClientPointService) Refund(_ context.Context, _ apimodel.ProductTarget, _ apimodel.PointRefundInput) (apimodel.PointOpBrief, error) {
	return s.opBrief, s.err
}

func (s *stubClientPointService) Grant(_ context.Context, _ apimodel.ProductTarget, _ apimodel.PointGrantInput) (apimodel.PointOpBrief, error) {
	return s.opBrief, s.err
}

func (s *stubClientPointService) Freeze(_ context.Context, _ apimodel.ProductTarget, _ apimodel.PointFreezeInput) (apimodel.PointOpBrief, error) {
	return s.opBrief, s.err
}

func (s *stubClientPointService) Settle(_ context.Context, _ apimodel.ProductTarget, _ apimodel.PointSettleInput) (apimodel.PointOpBrief, error) {
	return s.opBrief, s.err
}

func (s *stubClientPointService) Unfreeze(_ context.Context, _ apimodel.ProductTarget, _ apimodel.PointUnfreezeInput) (apimodel.PointOpBrief, error) {
	return s.opBrief, s.err
}

func (s *stubClientPointService) GetOpStatus(_ context.Context, _ apimodel.ProductTarget, _, _ int, _ string) (apimodel.PointOpBrief, error) {
	return s.opBrief, s.err
}

func TestClientAndAdminPointHTTPBoundariesAndExplicitActualPointsJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &stubClientPointService{
		summary: apimodel.ClientPointSummary{
			AvailableBalance:   sharedmodel.PointAmountFromCenti(8825),
			PermanentBalance:   sharedmodel.PointAmountFromCenti(5000),
			TemporaryBalance:   sharedmodel.PointAmountFromCenti(3825),
			ActivityBalance:    sharedmodel.PointAmountFromCenti(1825),
			PendingDeduct:      sharedmodel.PointAmountFromCenti(1000),
			NearestExpirePoint: sharedmodel.PointAmountFromCenti(2000),
		},
		opBrief: apimodel.PointOpBrief{
			OpNo:             "PT202612291700001122334455667788",
			IdempotencyKey:   "idem-001",
			OpType:           "deduct",
			Points:           sharedmodel.PointAmountFromCenti(1255),
			ActualPoints:     0, // Pending 或活动封顶入账 0 时也必须显式序列化 "actualPoints":0
			AvailableBalance: sharedmodel.PointAmountFromCenti(7570),
			Status:           sharedmodel.PointOpStatusPending,
		},
	}
	srv := apiv1.NewPointServer(stub)

	r := gin.New()
	r.Use(func(ctx *gin.Context) {
		ctx.Set(httpmw.ProductContextKey, httpmw.ProductContext{ID: 1, Key: "test", QueueMode: "shared"})
		switch ctx.GetHeader("X-Auth") {
		case "bearer":
			ctx.Set(httpmw.UserPrincipalContextKey, httpmw.UserPrincipal{UserID: 9, Internal: false})
		case "syskey":
			ctx.Set(httpmw.UserPrincipalContextKey, httpmw.UserPrincipal{UserID: 9, Internal: true, ClientID: "biz"})
		}
		ctx.Next()
	})
	r.GET("/api/v1/users/me/points", httpmw.RequireUserAuth(), srv.MySummary)
	r.POST("/api/v1/points/deduct", httpmw.RequireUserAuth(), httpmw.RequireInternalSysKey(), srv.Deduct)
	r.POST("/api/v1/points/refund", httpmw.RequireUserAuth(), httpmw.RequireInternalSysKey(), srv.Refund)
	r.POST("/api/v1/points/grant", httpmw.RequireUserAuth(), httpmw.RequireInternalSysKey(), srv.Grant)
	r.POST("/api/v1/points/freeze", httpmw.RequireUserAuth(), httpmw.RequireInternalSysKey(), srv.Freeze)
	r.POST("/api/v1/points/settle", httpmw.RequireUserAuth(), httpmw.RequireInternalSysKey(), srv.Settle)
	r.POST("/api/v1/points/unfreeze", httpmw.RequireUserAuth(), httpmw.RequireInternalSysKey(), srv.Unfreeze)
	r.GET("/api/v1/points/ops", httpmw.RequireUserAuth(), httpmw.RequireInternalSysKey(), srv.GetOp)

	// 1. 普通 Bearer 用户可读个人积分汇总，但调用扣积分必须被 403 INTERNAL_AUTH_REQUIRED 拒绝
	wSum := httptest.NewRecorder()
	reqSum := httptest.NewRequest(http.MethodGet, "/api/v1/users/me/points", nil)
	reqSum.Header.Set("X-Auth", "bearer")
	r.ServeHTTP(wSum, reqSum)
	if wSum.Code != http.StatusOK || !strings.Contains(wSum.Body.String(), `"availableBalance":88.25`) {
		t.Fatalf("expected 200 with 88.25 balance, got %d body=%s", wSum.Code, wSum.Body.String())
	}

	wForbid := httptest.NewRecorder()
	reqForbid := httptest.NewRequest(http.MethodPost, "/api/v1/points/deduct", strings.NewReader(`{"idempotencyKey":"k1","points":1.5}`))
	reqForbid.Header.Set("X-Auth", "bearer")
	r.ServeHTTP(wForbid, reqForbid)
	if wForbid.Code != http.StatusForbidden || !strings.Contains(wForbid.Body.String(), "INTERNAL_AUTH_REQUIRED") {
		t.Fatalf("expected 403 INTERNAL_AUTH_REQUIRED, got %d body=%s", wForbid.Code, wForbid.Body.String())
	}

	// 2. sysKey 调用扣积分：验证 3 位小数被 400 INVALID_POINTS_PRECISION 拒绝；2 位小数成功且显式含 "actualPoints":0
	wPrec := httptest.NewRecorder()
	reqPrec := httptest.NewRequest(http.MethodPost, "/api/v1/points/deduct", strings.NewReader(`{"idempotencyKey":"k1","points":12.345}`))
	reqPrec.Header.Set("X-Auth", "syskey")
	r.ServeHTTP(wPrec, reqPrec)
	if wPrec.Code != http.StatusBadRequest || !strings.Contains(wPrec.Body.String(), "INVALID_POINTS_PRECISION") {
		t.Fatalf("expected 400 INVALID_POINTS_PRECISION, got %d body=%s", wPrec.Code, wPrec.Body.String())
	}

	wOk := httptest.NewRecorder()
	reqOk := httptest.NewRequest(http.MethodPost, "/api/v1/points/deduct", strings.NewReader(`{"idempotencyKey":"idem-001","points":12.55}`))
	reqOk.Header.Set("X-Auth", "syskey")
	r.ServeHTTP(wOk, reqOk)
	if wOk.Code != http.StatusOK || !strings.Contains(wOk.Body.String(), `"actualPoints":0`) || !strings.Contains(wOk.Body.String(), `"points":12.55`) {
		t.Fatalf("expected explicit actualPoints:0 and points:12.55, got %d body=%s", wOk.Code, wOk.Body.String())
	}

	// 2.1 全表唯一 idempotencyKey：查操作状态无需强制传 opType 即可直接定位
	wOp := httptest.NewRecorder()
	reqOp := httptest.NewRequest(http.MethodGet, "/api/v1/points/ops?idempotencyKey=idem-001", nil)
	reqOp.Header.Set("X-Auth", "syskey")
	r.ServeHTTP(wOp, reqOp)
	if wOp.Code != http.StatusOK || !strings.Contains(wOp.Body.String(), `"idempotencyKey":"idem-001"`) {
		t.Fatalf("expected 200 on GET /points/ops without opType, got %d body=%s", wOp.Code, wOp.Body.String())
	}

	// 3. 管理端积分发分与套餐创建同样精准拦截 3 位小数
	adminPointSrv := admincommerce.NewPointServer(nil)
	adminPlanSrv := adminv1.NewPlanServer(nil)
	ar := gin.New()
	ar.Use(func(ctx *gin.Context) {
		ctx.Set(httpmw.ProductContextKey, httpmw.ProductContext{ID: 1, Key: "test"})
		ctx.Next()
	})
	ar.POST("/admin/v1/point-grants", adminPointSrv.GrantByAdmin)
	ar.POST("/admin/v1/point-deductions", adminPointSrv.DeductByAdmin)
	ar.POST("/admin/v1/points-plans", adminPlanSrv.CreatePoints)

	for _, pathAndBody := range []struct{ path, body string }{
		{"/admin/v1/point-grants", `{"userId":1,"pointType":1,"points":0.125}`},
		{"/admin/v1/point-deductions", `{"userId":1,"points":0.125,"remark":"fix"}`},
		{"/admin/v1/points-plans", `{"code":"p1","name":"P1","priceCents":100,"planInfo":{"points":10.555,"bonusPoints":0,"expireDays":0}}`},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, pathAndBody.path, bytes.NewBufferString(pathAndBody.body))
		ar.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "INVALID_POINTS_PRECISION") {
			t.Fatalf("path %s expected 400 INVALID_POINTS_PRECISION, got %d body=%s", pathAndBody.path, w.Code, w.Body.String())
		}
	}
}

type stubWorkerPointStore struct {
	res handlers.PointOperationExecResult
	err error
}

func (s *stubWorkerPointStore) ExecutePointOperationIdempotent(_ context.Context, _ int, _, _ string, _ messaging.PointsOperationPayload) (handlers.PointOperationExecResult, error) {
	return s.res, s.err
}

func TestWorkerPointOperationHandlerPermanentAndSuccess(t *testing.T) {
	store := &stubWorkerPointStore{res: handlers.PointOperationExecResult{Status: sharedmodel.PointOpStatusSucceeded}}
	h := handlers.NewPointOperationHandler(store, nil)
	if h.EventType() != messaging.EventPointsOperationRequested {
		t.Fatalf("unexpected event type %q", h.EventType())
	}

	// 缺失 productId 或非法载荷应判定为 Permanent 永久错误（直接进 DLQ，不无意义重试）
	errNoProd := h.Handle(context.Background(), messaging.Event{ID: "m1", ProductID: 0, Payload: json.RawMessage(`{"opId":1}`)})
	if errNoProd == nil || !consumer.IsPermanent(errNoProd) {
		t.Fatalf("expected permanent error for missing productId, got %v", errNoProd)
	}
	errBadJSON := h.Handle(context.Background(), messaging.Event{ID: "m2", ProductID: 1, Payload: json.RawMessage(`{"opId":0}`)})
	if errBadJSON == nil || !consumer.IsPermanent(errBadJSON) {
		t.Fatalf("expected permanent error for opId=0, got %v", errBadJSON)
	}

	// 正常载荷消费成功
	evt, err := messaging.NewProductEvent(messaging.EventPointsOperationRequested, 1, "req-1", messaging.PointsOperationPayload{
		OpID: 42, OpNo: "PT1", UserID: 7, OpType: sharedmodel.PointOpTypeDeduct, IdempotencyKey: "idem-42",
	})
	if err != nil {
		t.Fatalf("NewProductEvent failed: %v", err)
	}
	if err := h.Handle(context.Background(), evt); err != nil {
		t.Fatalf("expected handler success, got %v", err)
	}

	// 核对管理端积分权限已注册到全局 PermissionCatalog（含高危核减权限）
	var hasRead, hasGrant, hasDeduct bool
	for _, p := range adminmodel.PermissionCatalog {
		if p.Code == "product.points.read" {
			hasRead = true
		}
		if p.Code == "product.points.grant" {
			hasGrant = true
		}
		if p.Code == "product.points.deduct" {
			hasDeduct = true
		}
	}
	if !hasRead || !hasGrant || !hasDeduct {
		t.Fatalf("expected product.points.read/grant/deduct in PermissionCatalog")
	}
}
