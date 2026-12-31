package model

// DashboardSummary 表示统计区间内的核心经营汇总指标（金额单位均为整数分）。
type DashboardSummary struct {
	NewUsers          int64
	TotalDAU          int64
	PaidOrders        int64
	PaidUsers         int64
	PaidAmountCents   int64
	RefundOrders      int64
	RefundAmountCents int64
	NetAmountCents    int64
	PayConversionRate float64
}

// DashboardTrendItem 表示单个自然日的经营趋势数据点。
type DashboardTrendItem struct {
	StatDate          string
	NewUsers          int64
	DAU               int64
	PaidOrders        int64
	PaidUsers         int64
	PaidAmountCents   int64
	RefundOrders      int64
	RefundAmountCents int64
	NetAmountCents    int64
}

// PlatformProductRankItem 表示平台全局大盘中单个授权产品的区间经营汇总排行项。
type PlatformProductRankItem struct {
	ProductID         int
	ProductKey        string
	ProductName       string
	NewUsers          int64
	TotalDAU          int64
	PaidOrders        int64
	PaidAmountCents   int64
	RefundAmountCents int64
	NetAmountCents    int64
}

// PlatformDashboard 聚合平台全局大盘的区间 KPI、每日趋势与授权产品排行。
type PlatformDashboard struct {
	StartDate string
	EndDate   string
	Summary   DashboardSummary
	Trends    []DashboardTrendItem
	Products  []PlatformProductRankItem
}

// DashboardFunnel 表示单产品大盘的新增 → 活跃 → 付费用户转化漏斗。
type DashboardFunnel struct {
	NewUsers  int64
	TotalDAU  int64
	PaidUsers int64
}

// DashboardPlanRankItem 表示单产品大盘的套餐营收排行项。
type DashboardPlanRankItem struct {
	PlanID            int
	PlanType          int
	PlanName          string
	PaidOrders        int64
	PaidAmountCents   int64
	RefundOrders      int64
	RefundAmountCents int64
	NetAmountCents    int64
}

// DashboardSourceRankItem 表示单产品大盘的推广渠道转化排行项。
type DashboardSourceRankItem struct {
	SourceID        int
	SourceCode      string
	UniqueDevices   int64
	PaidOrders      int64
	PaidAmountCents int64
}

// ProductDashboard 聚合单产品经营大盘的区间 KPI、每日趋势、转化漏斗、套餐排行与渠道转化排行。
type ProductDashboard struct {
	StartDate  string
	EndDate    string
	Summary    DashboardSummary
	Trends     []DashboardTrendItem
	Funnel     DashboardFunnel
	TopPlans   []DashboardPlanRankItem
	TopSources []DashboardSourceRankItem
}
