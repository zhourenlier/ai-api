package model

import "time"

// Coupon 表示管理端读取或写入的单条未软删优惠券模板领域对象，屏蔽底层 Ent 类型。
type Coupon struct {
	ID               int
	Code             string
	Name             string
	IsPublic         bool
	ScopeType        int
	PlanTypes        []int
	PlanIDs          []int
	DiscountType     int
	DiscountValue    int64
	MinAmountCents   int64
	ClaimStartAt     *time.Time
	ClaimEndAt       *time.Time
	ExpireType       int
	ExpireDays       int
	ExpireAt         *time.Time
	TotalCount       int
	PerUserLimit     int
	ClaimedCount     int
	ClaimedUserCount int
	UsedCount        int
	UsedUserCount    int
	Status           int
	Remark           string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// CouponListFilter 描述管理后台分页查询未软删优惠券模板的过滤条件。
type CouponListFilter struct {
	Keyword  string
	Status   *int
	IsPublic *bool
}

// CouponUpsertInput 描述后台新增或修改优惠券模板的完整业务入参。
type CouponUpsertInput struct {
	Code           string
	Name           string
	IsPublic       bool
	ScopeType      int
	PlanTypes      []int
	PlanIDs        []int
	DiscountType   int
	DiscountValue  int64
	MinAmountCents int64
	ClaimStartAt   *time.Time
	ClaimEndAt     *time.Time
	ExpireType     int
	ExpireDays     int
	ExpireAt       *time.Time
	TotalCount     int
	PerUserLimit   int
	Status         int
	Remark         string
}

// UserCoupon 表示管理端查看的单条用户持券实例（含批量回填的券名称与编码）。
type UserCoupon struct {
	ID         int
	CouponID   int
	CouponCode string
	CouponName string
	UserID     int
	Status     int
	OrderNo    string
	ExpireAt   time.Time
	ClaimedAt  time.Time
	UsedAt     *time.Time
}

// UserCouponListFilter 描述管理后台分页查询用户领券明细的筛选条件。
type UserCouponListFilter struct {
	UserID   *int
	CouponID *int
	Status   *int
}

// CouponUsage 表示管理端查看的单条优惠券核销与退回记录。
type CouponUsage struct {
	ID            int
	CouponID      int
	CouponCode    string
	CouponName    string
	UserCouponID  int
	UserID        int
	OrderNo       string
	DiscountCents int64
	Status        int
	UsedAt        time.Time
	RefundedAt    *time.Time
}

// CouponUsageListFilter 描述管理后台分页查询优惠券使用记录的筛选条件。
type CouponUsageListFilter struct {
	CouponID *int
	UserID   *int
	OrderNo  string
	Status   *int
}
