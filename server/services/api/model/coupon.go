package model

import "time"

// ClientCoupon 描述面向 C 端公开领券中心展示的可领取优惠券摘要。
type ClientCoupon struct {
	ID             int        `json:"id"`
	Code           string     `json:"code"`
	Name           string     `json:"name"`
	ScopeType      int        `json:"scopeType"`
	PlanTypes      []int      `json:"planTypes"`
	PlanIDs        []int      `json:"planIds"`
	DiscountType   int        `json:"discountType"`
	DiscountValue  int64      `json:"discountValue"`
	MinAmountCents int64      `json:"minAmountCents"`
	ClaimStartAt   *time.Time `json:"claimStartAt,omitempty"`
	ClaimEndAt     *time.Time `json:"claimEndAt,omitempty"`
	ExpireType     int        `json:"expireType"`
	ExpireDays     int        `json:"expireDays"`
	ExpireAt       *time.Time `json:"expireAt,omitempty"`
	TotalCount     int        `json:"totalCount"`
	ClaimedCount   int        `json:"claimedCount"`
	PerUserLimit   int        `json:"perUserLimit"`
}

// ClientUserCoupon 描述面向 C 端“我的优惠券”列表展示的单张持券实例与券规则信息。
type ClientUserCoupon struct {
	ID             int        `json:"id"`
	CouponID       int        `json:"couponId"`
	CouponCode     string     `json:"couponCode"`
	CouponName     string     `json:"couponName"`
	ScopeType      int        `json:"scopeType"`
	PlanTypes      []int      `json:"planTypes"`
	PlanIDs        []int      `json:"planIds"`
	DiscountType   int        `json:"discountType"`
	DiscountValue  int64      `json:"discountValue"`
	MinAmountCents int64      `json:"minAmountCents"`
	Status         int        `json:"status"`
	IsExpired      bool       `json:"isExpired"`
	OrderNo        string     `json:"orderNo"`
	ExpireAt       time.Time  `json:"expireAt"`
	ClaimedAt      time.Time  `json:"claimedAt"`
	UsedAt         *time.Time `json:"usedAt,omitempty"`
}
