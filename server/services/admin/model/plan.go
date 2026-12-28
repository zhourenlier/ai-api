package model

import (
	"time"

	sharedmodel "project.com/model"
)

// Plan 表示管理端读取或写入的单条未软删套餐领域对象，屏蔽底层 Ent 类型。
type Plan struct {
	ID                 int
	PlanType           int
	Code               string
	Name               string
	Subtitle           string
	Badge              string
	Currency           string
	PriceCents         int64
	OriginalPriceCents int64
	AllowCustomPrice   bool
	Status             int
	SortOrder          int
	PaymentConfig      sharedmodel.PlanPaymentConfig
	MembershipInfo     *sharedmodel.MembershipPlanInfo
	PointsInfo         *sharedmodel.PointsPlanInfo
	Params             map[string]any
	Remark             string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// PlanListFilter 描述后台按套餐类型分页查询未软删套餐的筛选条件。
type PlanListFilter struct {
	Keyword      string
	Status       *int
	WechatMchID  string
	AlipayMchID  string
	IOSProductID string
}

// PlanCreateInput 描述后台新增套餐时的公共与按类型强校验输入。
type PlanCreateInput struct {
	PlanType           int
	Code               string
	Name               string
	Subtitle           string
	Badge              string
	Currency           string
	PriceCents         int64
	OriginalPriceCents int64
	AllowCustomPrice   bool
	Status             *int
	SortOrder          *int
	PaymentConfig      sharedmodel.PlanPaymentConfig
	MembershipInfo     *sharedmodel.MembershipPlanInfo
	PointsInfo         *sharedmodel.PointsPlanInfo
	Params             map[string]any
	Remark             string
}

// PlanUpdateInput 描述后台局部更新套餐时的可选修改字段（nil 表示保持原值）。
type PlanUpdateInput struct {
	Code               *string
	Name               *string
	Subtitle           *string
	Badge              *string
	Currency           *string
	PriceCents         *int64
	OriginalPriceCents *int64
	AllowCustomPrice   *bool
	Status             *int
	SortOrder          *int
	PaymentConfig      *sharedmodel.PlanPaymentConfig
	MembershipInfo     *sharedmodel.MembershipPlanInfo
	PointsInfo         *sharedmodel.PointsPlanInfo
	Params             map[string]any
	HasParams          bool
	Remark             *string
}

// PlanPersistCreateInput 描述经业务校验与归一化后的新增套餐持久化领域入参，解耦 biz 与 data/product。
type PlanPersistCreateInput struct {
	PlanType           int
	Code               string
	Name               string
	Subtitle           string
	Badge              string
	Currency           string
	PriceCents         int64
	OriginalPriceCents int64
	AllowCustomPrice   bool
	Status             int
	SortOrder          int
	PaymentConfig      sharedmodel.PlanPaymentConfig
	PlanInfo           map[string]any
	Params             map[string]any
	Remark             string
}

// PlanPersistUpdateInput 描述经业务校验与合并后的更新套餐持久化领域入参，解耦 biz 与 data/product。
type PlanPersistUpdateInput struct {
	Code               string
	Name               string
	Subtitle           string
	Badge              string
	Currency           string
	PriceCents         int64
	OriginalPriceCents int64
	AllowCustomPrice   bool
	Status             int
	SortOrder          int
	PaymentConfig      sharedmodel.PlanPaymentConfig
	PlanInfo           map[string]any
	Params             map[string]any
	Remark             string
}
