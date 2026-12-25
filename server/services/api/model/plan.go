package model

import sharedmodel "project.com/model"

// ClientPlanPaymentConfig 描述面向客户端的脱敏支付配置，严禁包含微信/支付宝后端收单商户号。
type ClientPlanPaymentConfig struct {
	IOSProductID     string `json:"iosProductId,omitempty"`
	AndroidProductID string `json:"androidProductId,omitempty"`
	AutoRenew        bool   `json:"autoRenew,omitempty"`
}

// ClientPlan 表示面向客户端展示的已启用套餐只读领域对象（隐藏后台内部备注与后端收单商户号）。
type ClientPlan struct {
	ID                 int                             `json:"id"`
	PlanType           int                             `json:"planType"`
	Code               string                          `json:"code"`
	Name               string                          `json:"name"`
	Subtitle           string                          `json:"subtitle"`
	Badge              string                          `json:"badge"`
	Currency           string                          `json:"currency"`
	PriceCents         int64                           `json:"priceCents"`
	OriginalPriceCents int64                           `json:"originalPriceCents"`
	SortOrder          int                             `json:"sortOrder"`
	PaymentConfig      ClientPlanPaymentConfig         `json:"paymentConfig"`
	MembershipInfo     *sharedmodel.MembershipPlanInfo `json:"membershipInfo,omitempty"`
	PointsInfo         *sharedmodel.PointsPlanInfo     `json:"pointsInfo,omitempty"`
	Params             map[string]any                  `json:"params"`
}
