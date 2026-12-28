package unit_test

import (
	"strings"
	"testing"
	"time"

	sharedmodel "project.com/model"
)

func TestCouponDiscountCalculation(t *testing.T) {
	// 1. 固定立减大于等于套餐金额 -> 免费 0 元支付
	fixedRule := sharedmodel.CouponRule{
		ScopeType:     sharedmodel.CouponScopePlanIDs,
		PlanIDs:       []int{10, 11},
		DiscountType:  sharedmodel.CouponDiscountTypeFixed,
		DiscountValue: 5000,
	}
	discount, payable, err := sharedmodel.CalculateCouponDiscount(fixedRule, sharedmodel.PlanTypeMembership, 10, 2900)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if discount != 2900 || payable != 0 {
		t.Fatalf("expected discount=2900 payable=0, got discount=%d payable=%d", discount, payable)
	}

	// 2. 不匹配套餐 ID 必须拒绝
	if _, _, err := sharedmodel.CalculateCouponDiscount(fixedRule, sharedmodel.PlanTypeMembership, 99, 2900); err == nil {
		t.Fatal("expected scope mismatch error")
	}

	// 3. 百分比 100% 折扣券 -> 0 元全免
	percentRule := sharedmodel.CouponRule{
		ScopeType:     sharedmodel.CouponScopePlanTypes,
		PlanTypes:     []int{sharedmodel.PlanTypeMembership},
		DiscountType:  sharedmodel.CouponDiscountTypePercent,
		DiscountValue: 100,
	}
	discount, payable, err = sharedmodel.CalculateCouponDiscount(percentRule, sharedmodel.PlanTypeMembership, 1, 9900)
	if err != nil || discount != 9900 || payable != 0 {
		t.Fatalf("expected 100%% discount free pay, got d=%d p=%d err=%v", discount, payable, err)
	}

	// 4. 百分比 20% 减免（8折）
	percentRule.DiscountValue = 20
	discount, payable, err = sharedmodel.CalculateCouponDiscount(percentRule, sharedmodel.PlanTypeMembership, 1, 10000)
	if err != nil || discount != 2000 || payable != 8000 {
		t.Fatalf("expected 20%% off (2000/8000), got d=%d p=%d err=%v", discount, payable, err)
	}
}

func TestMembershipComputeStackingLazyDowngradeAndLifetimeRefund(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	// Day 0: 购买 30 天高级版（version=2）
	g1 := sharedmodel.MembershipGrantSnapshot{
		ID: 1, Version: sharedmodel.MembershipVersionAdvanced,
		GrantedSeconds: 30 * 86400, CreatedAt: base,
	}
	// Day 10: 叠加 7 天旗舰版（version=4）-> 旗舰版优先跑 7 天，高级版剩 20 天顺延
	g2 := sharedmodel.MembershipGrantSnapshot{
		ID: 2, Version: sharedmodel.MembershipVersionFlagship,
		GrantedSeconds: 7 * 86400, CreatedAt: base.Add(10 * 24 * time.Hour),
	}

	// Day 12 检查：应为旗舰版（4），versionExpire=Day 17，总 expire=Day 37
	stateDay12 := sharedmodel.ComputeMembershipState([]sharedmodel.MembershipGrantSnapshot{g1, g2}, base.Add(12*24*time.Hour))
	if stateDay12.Status != sharedmodel.MembershipStatusNormal || stateDay12.Version != sharedmodel.MembershipVersionFlagship {
		t.Fatalf("expected flagship on day 12, got %+v", stateDay12)
	}
	if !stateDay12.VersionExpireAt.Equal(base.Add(17 * 24 * time.Hour)) {
		t.Fatalf("expected flagship expire day 17, got %v", stateDay12.VersionExpireAt)
	}
	if !stateDay12.ExpireAt.Equal(base.Add(37 * 24 * time.Hour)) {
		t.Fatalf("expected total expire day 37, got %v", stateDay12.ExpireAt)
	}

	// Day 18 惰性降级检查：旗舰版自然到期，应自动切回高级版（2），总 expire 仍为 Day 37
	stateDay18 := sharedmodel.ComputeMembershipState([]sharedmodel.MembershipGrantSnapshot{g1, g2}, base.Add(18*24*time.Hour))
	if stateDay18.Status != sharedmodel.MembershipStatusNormal || stateDay18.Version != sharedmodel.MembershipVersionAdvanced {
		t.Fatalf("expected lazy downgrade to advanced on day 18, got %+v", stateDay18)
	}
	if !stateDay18.ExpireAt.Equal(base.Add(37 * 24 * time.Hour)) {
		t.Fatalf("expected total expire day 37 after downgrade, got %v", stateDay18.ExpireAt)
	}

	// Day 15 叠加永久超级版（version=3, is_lifetime=true）-> status=1 永久有效
	g3 := sharedmodel.MembershipGrantSnapshot{
		ID: 3, Version: sharedmodel.MembershipVersionSuper,
		IsLifetime: true, CreatedAt: base.Add(15 * 24 * time.Hour),
	}
	stateLife := sharedmodel.ComputeMembershipState([]sharedmodel.MembershipGrantSnapshot{g1, g2, g3}, base.Add(16*24*time.Hour))
	if stateLife.Status != sharedmodel.MembershipStatusLifetime || stateLife.Version != sharedmodel.MembershipVersionSuper || stateLife.ExpireAt != nil {
		t.Fatalf("expected lifetime super membership, got %+v", stateLife)
	}
	if !sharedmodel.IsActiveMembership(stateLife.Status, stateLife.ExpireAt, base.Add(1000*24*time.Hour)) {
		t.Fatal("expected lifetime membership always active")
	}

	// 若永久超级版退款撤销，重算剩余 [g1, g2] 在 Day 16 应无损回退至定期旗舰版 status=0
	stateAfterRefund := sharedmodel.ComputeMembershipState([]sharedmodel.MembershipGrantSnapshot{g1, g2}, base.Add(16*24*time.Hour))
	if stateAfterRefund.Status != sharedmodel.MembershipStatusNormal || stateAfterRefund.Version != sharedmodel.MembershipVersionFlagship {
		t.Fatalf("expected seamless fallback to periodic flagship after lifetime refund, got %+v", stateAfterRefund)
	}
}

func TestOrderParamsMergeAndPaymentCallbackValidation(t *testing.T) {
	merged, err := sharedmodel.MergeOrderParams(map[string]any{"a": 1}, map[string]any{"sub_sn": "SUB-001"})
	if err != nil || merged["a"] != 1 || merged["sub_sn"] != "SUB-001" {
		t.Fatalf("unexpected merge result: %+v err=%v", merged, err)
	}
	if _, err := sharedmodel.MergeOrderParams(nil, map[string]any{"big": strings.Repeat("x", sharedmodel.OrderMaxParamsBytes+1)}); err == nil {
		t.Fatal("expected 16KB limit error")
	}
	orderNo := sharedmodel.GenerateOrderNo(time.Now())
	if !strings.HasPrefix(orderNo, "ORD") || len(orderNo) != 27 {
		t.Fatalf("unexpected orderNo format: %q", orderNo)
	}
	if msg := sharedmodel.ValidatePaymentCallbackSetting(sharedmodel.PaymentCallbackSetting{Enabled: true, NotifyURL: ""}); msg == "" {
		t.Fatal("expected validation error when enabled without notify_url")
	}
	if msg := sharedmodel.ValidatePaymentCallbackSetting(sharedmodel.PaymentCallbackSetting{Enabled: true, NotifyURL: "https://example.com/hook"}); msg != "" {
		t.Fatalf("expected valid callback url, got %q", msg)
	}
}
