package v1

import (
	"github.com/gin-gonic/gin"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
)

type dashboardSummaryResponse struct {
	NewUsers          int64   `json:"newUsers"`
	TotalDAU          int64   `json:"totalDau"`
	PaidOrders        int64   `json:"paidOrders"`
	PaidUsers         int64   `json:"paidUsers"`
	PaidAmountCents   int64   `json:"paidAmountCents"`
	RefundOrders      int64   `json:"refundOrders"`
	RefundAmountCents int64   `json:"refundAmountCents"`
	NetAmountCents    int64   `json:"netAmountCents"`
	PayConversionRate float64 `json:"payConversionRate"`
}

type dashboardTrendResponse struct {
	StatDate          string `json:"statDate"`
	NewUsers          int64  `json:"newUsers"`
	DAU               int64  `json:"dau"`
	PaidOrders        int64  `json:"paidOrders"`
	PaidUsers         int64  `json:"paidUsers"`
	PaidAmountCents   int64  `json:"paidAmountCents"`
	RefundOrders      int64  `json:"refundOrders"`
	RefundAmountCents int64  `json:"refundAmountCents"`
	NetAmountCents    int64  `json:"netAmountCents"`
}

type platformProductRankResponse struct {
	ProductID         int    `json:"productId"`
	ProductKey        string `json:"productKey"`
	ProductName       string `json:"productName"`
	NewUsers          int64  `json:"newUsers"`
	TotalDAU          int64  `json:"totalDau"`
	PaidOrders        int64  `json:"paidOrders"`
	PaidAmountCents   int64  `json:"paidAmountCents"`
	RefundAmountCents int64  `json:"refundAmountCents"`
	NetAmountCents    int64  `json:"netAmountCents"`
}

type platformDashboardResponse struct {
	StartDate string                        `json:"startDate"`
	EndDate   string                        `json:"endDate"`
	Summary   dashboardSummaryResponse      `json:"summary"`
	Trends    []dashboardTrendResponse      `json:"trends"`
	Products  []platformProductRankResponse `json:"products"`
}

type dashboardFunnelResponse struct {
	NewUsers  int64 `json:"newUsers"`
	TotalDAU  int64 `json:"totalDau"`
	PaidUsers int64 `json:"paidUsers"`
}

type dashboardPlanRankResponse struct {
	PlanID            int    `json:"planId"`
	PlanType          int    `json:"planType"`
	PlanName          string `json:"planName"`
	PaidOrders        int64  `json:"paidOrders"`
	PaidAmountCents   int64  `json:"paidAmountCents"`
	RefundOrders      int64  `json:"refundOrders"`
	RefundAmountCents int64  `json:"refundAmountCents"`
	NetAmountCents    int64  `json:"netAmountCents"`
}

type dashboardSourceRankResponse struct {
	SourceID        int    `json:"sourceId"`
	SourceCode      string `json:"sourceCode"`
	UniqueDevices   int64  `json:"uniqueDevices"`
	PaidOrders      int64  `json:"paidOrders"`
	PaidAmountCents int64  `json:"paidAmountCents"`
}

type productDashboardResponse struct {
	StartDate  string                        `json:"startDate"`
	EndDate    string                        `json:"endDate"`
	Summary    dashboardSummaryResponse      `json:"summary"`
	Trends     []dashboardTrendResponse      `json:"trends"`
	Funnel     dashboardFunnelResponse       `json:"funnel"`
	TopPlans   []dashboardPlanRankResponse   `json:"topPlans"`
	TopSources []dashboardSourceRankResponse `json:"topSources"`
}

// DashboardServer 处理管理端平台全局与单产品经营数据大盘查询接口。
type DashboardServer struct{ dashboard DashboardService }

// NewDashboardServer 创建管理端数据大盘 HTTP Handler。
func NewDashboardServer(dashboard DashboardService) *DashboardServer {
	return &DashboardServer{dashboard: dashboard}
}

// GetPlatform 返回当前管理员授权产品范围内的平台全局经营大盘数据。
func (s *DashboardServer) GetPlatform(ctx *gin.Context) {
	data, err := s.dashboard.GetPlatform(ctx.Request.Context(), ctx.Query("startDate"), ctx.Query("endDate"), principal(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	products := make([]platformProductRankResponse, 0, len(data.Products))
	for _, p := range data.Products {
		products = append(products, platformProductRankResponse{
			ProductID:         p.ProductID,
			ProductKey:        p.ProductKey,
			ProductName:       p.ProductName,
			NewUsers:          p.NewUsers,
			TotalDAU:          p.TotalDAU,
			PaidOrders:        p.PaidOrders,
			PaidAmountCents:   p.PaidAmountCents,
			RefundAmountCents: p.RefundAmountCents,
			NetAmountCents:    p.NetAmountCents,
		})
	}
	httpx.Success(ctx, platformDashboardResponse{
		StartDate: data.StartDate,
		EndDate:   data.EndDate,
		Summary:   toDashboardSummaryView(data.Summary),
		Trends:    toDashboardTrendViews(data.Trends),
		Products:  products,
	}, "platform dashboard loaded")
}

// GetProduct 返回当前 X-Product-Key 对应产品的经营大盘数据。
func (s *DashboardServer) GetProduct(ctx *gin.Context) {
	productCtx, ok := httpmw.RequireProductContext(ctx)
	if !ok {
		return
	}
	data, err := s.dashboard.GetProduct(ctx.Request.Context(), productCtx.ID, ctx.Query("startDate"), ctx.Query("endDate"))
	if err != nil {
		writeError(ctx, err)
		return
	}
	plans := make([]dashboardPlanRankResponse, 0, len(data.TopPlans))
	for _, p := range data.TopPlans {
		plans = append(plans, dashboardPlanRankResponse{
			PlanID:            p.PlanID,
			PlanType:          p.PlanType,
			PlanName:          p.PlanName,
			PaidOrders:        p.PaidOrders,
			PaidAmountCents:   p.PaidAmountCents,
			RefundOrders:      p.RefundOrders,
			RefundAmountCents: p.RefundAmountCents,
			NetAmountCents:    p.NetAmountCents,
		})
	}
	sources := make([]dashboardSourceRankResponse, 0, len(data.TopSources))
	for _, src := range data.TopSources {
		sources = append(sources, dashboardSourceRankResponse{
			SourceID:        src.SourceID,
			SourceCode:      src.SourceCode,
			UniqueDevices:   src.UniqueDevices,
			PaidOrders:      src.PaidOrders,
			PaidAmountCents: src.PaidAmountCents,
		})
	}
	httpx.Success(ctx, productDashboardResponse{
		StartDate: data.StartDate,
		EndDate:   data.EndDate,
		Summary:   toDashboardSummaryView(data.Summary),
		Trends:    toDashboardTrendViews(data.Trends),
		Funnel: dashboardFunnelResponse{
			NewUsers:  data.Funnel.NewUsers,
			TotalDAU:  data.Funnel.TotalDAU,
			PaidUsers: data.Funnel.PaidUsers,
		},
		TopPlans:   plans,
		TopSources: sources,
	}, "product dashboard loaded")
}

// toDashboardSummaryView 将大盘汇总领域模型转换为 HTTP 响应体。
func toDashboardSummaryView(s model.DashboardSummary) dashboardSummaryResponse {
	return dashboardSummaryResponse{
		NewUsers:          s.NewUsers,
		TotalDAU:          s.TotalDAU,
		PaidOrders:        s.PaidOrders,
		PaidUsers:         s.PaidUsers,
		PaidAmountCents:   s.PaidAmountCents,
		RefundOrders:      s.RefundOrders,
		RefundAmountCents: s.RefundAmountCents,
		NetAmountCents:    s.NetAmountCents,
		PayConversionRate: s.PayConversionRate,
	}
}

// toDashboardTrendViews 批量将每日趋势领域模型转换为 HTTP 响应列表。
func toDashboardTrendViews(items []model.DashboardTrendItem) []dashboardTrendResponse {
	result := make([]dashboardTrendResponse, 0, len(items))
	for _, item := range items {
		result = append(result, dashboardTrendResponse{
			StatDate:          item.StatDate,
			NewUsers:          item.NewUsers,
			DAU:               item.DAU,
			PaidOrders:        item.PaidOrders,
			PaidUsers:         item.PaidUsers,
			PaidAmountCents:   item.PaidAmountCents,
			RefundOrders:      item.RefundOrders,
			RefundAmountCents: item.RefundAmountCents,
			NetAmountCents:    item.NetAmountCents,
		})
	}
	return result
}
