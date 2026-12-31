package biz

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"project.com/conf"
	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

const (
	dashboardDefaultRangeDays = 30
	dashboardMaxRangeDays     = 90
	dashboardTopRankLimit     = 10
)

// DashboardUsecase 负责平台全局与单产品经营大盘的日期校验、汇总聚合与权限范围过滤。
type DashboardUsecase struct {
	repo repository.DashboardRepository
	cfg  *conf.Configs
}

// NewDashboardUsecase 创建管理端数据大盘业务编排用例。
func NewDashboardUsecase(repo repository.DashboardRepository, cfg *conf.Configs) *DashboardUsecase {
	return &DashboardUsecase{repo: repo, cfg: cfg}
}

// GetPlatform 按管理员授权产品范围聚合平台全局 KPI、每日趋势与产品营收排行。
func (u *DashboardUsecase) GetPlatform(ctx context.Context, startRaw, endRaw string, operator model.Principal) (model.PlatformDashboard, error) {
	startStr, endStr, _, _, err := u.resolveDateRange(startRaw, endRaw)
	if err != nil {
		return model.PlatformDashboard{}, err
	}
	rows, err := u.repo.ListPlatformDaily(ctx, startStr, endStr, operator.AllowedProductIDSlice())
	if err != nil {
		return model.PlatformDashboard{}, err
	}

	var summary model.DashboardSummary
	byDay := make(map[string]*model.DashboardTrendItem)
	byProduct := make(map[int]*model.PlatformProductRankItem)
	for _, row := range rows {
		summary.NewUsers += row.NewUsers
		summary.TotalDAU += row.DAU
		summary.PaidOrders += row.PaidOrders
		summary.PaidUsers += row.PaidUsers
		summary.PaidAmountCents += row.PaidAmountCents
		summary.RefundOrders += row.RefundOrders
		summary.RefundAmountCents += row.RefundAmountCents
		summary.NetAmountCents += row.NetAmountCents

		dayItem, exists := byDay[row.StatDate]
		if !exists {
			dayItem = &model.DashboardTrendItem{StatDate: row.StatDate}
			byDay[row.StatDate] = dayItem
		}
		dayItem.NewUsers += row.NewUsers
		dayItem.DAU += row.DAU
		dayItem.PaidOrders += row.PaidOrders
		dayItem.PaidUsers += row.PaidUsers
		dayItem.PaidAmountCents += row.PaidAmountCents
		dayItem.RefundOrders += row.RefundOrders
		dayItem.RefundAmountCents += row.RefundAmountCents
		dayItem.NetAmountCents += row.NetAmountCents

		prodItem, pExists := byProduct[row.ProductID]
		if !pExists {
			prodItem = &model.PlatformProductRankItem{
				ProductID:   row.ProductID,
				ProductKey:  row.ProductKey,
				ProductName: row.ProductName,
			}
			byProduct[row.ProductID] = prodItem
		}
		prodItem.NewUsers += row.NewUsers
		prodItem.TotalDAU += row.DAU
		prodItem.PaidOrders += row.PaidOrders
		prodItem.PaidAmountCents += row.PaidAmountCents
		prodItem.RefundAmountCents += row.RefundAmountCents
		prodItem.NetAmountCents += row.NetAmountCents
	}
	summary.PayConversionRate = computeConversionRate(summary.PaidUsers, summary.TotalDAU)

	trends := make([]model.DashboardTrendItem, 0, len(byDay))
	for _, item := range byDay {
		trends = append(trends, *item)
	}
	sort.Slice(trends, func(i, j int) bool { return trends[i].StatDate < trends[j].StatDate })

	products := make([]model.PlatformProductRankItem, 0, len(byProduct))
	for _, item := range byProduct {
		products = append(products, *item)
	}
	sort.Slice(products, func(i, j int) bool {
		if products[i].NetAmountCents != products[j].NetAmountCents {
			return products[i].NetAmountCents > products[j].NetAmountCents
		}
		return products[i].ProductID < products[j].ProductID
	})

	return model.PlatformDashboard{
		StartDate: startStr,
		EndDate:   endStr,
		Summary:   summary,
		Trends:    trends,
		Products:  products,
	}, nil
}

// GetProduct 查询单产品经营大盘的区间 KPI、每日趋势、付费漏斗、套餐排行与渠道转化排行。
func (u *DashboardUsecase) GetProduct(ctx context.Context, productID int, startRaw, endRaw string) (model.ProductDashboard, error) {
	startStr, endStr, rangeStart, rangeEnd, err := u.resolveDateRange(startRaw, endRaw)
	if err != nil {
		return model.ProductDashboard{}, err
	}
	trends, err := u.repo.ListProductOverview(ctx, productID, startStr, endStr)
	if err != nil {
		return model.ProductDashboard{}, err
	}
	topPlans, err := u.repo.ListProductTopPlans(ctx, productID, startStr, endStr, dashboardTopRankLimit)
	if err != nil {
		return model.ProductDashboard{}, err
	}
	topSources, err := u.repo.ListProductTopSources(ctx, productID, repository.DashboardRange{
		StartDate:  startStr,
		EndDate:    endStr,
		RangeStart: rangeStart,
		RangeEnd:   rangeEnd,
	}, dashboardTopRankLimit)
	if err != nil {
		return model.ProductDashboard{}, err
	}

	var summary model.DashboardSummary
	for _, row := range trends {
		summary.NewUsers += row.NewUsers
		summary.TotalDAU += row.DAU
		summary.PaidOrders += row.PaidOrders
		summary.PaidUsers += row.PaidUsers
		summary.PaidAmountCents += row.PaidAmountCents
		summary.RefundOrders += row.RefundOrders
		summary.RefundAmountCents += row.RefundAmountCents
		summary.NetAmountCents += row.NetAmountCents
	}
	summary.PayConversionRate = computeConversionRate(summary.PaidUsers, summary.TotalDAU)

	return model.ProductDashboard{
		StartDate: startStr,
		EndDate:   endStr,
		Summary:   summary,
		Trends:    trends,
		Funnel: model.DashboardFunnel{
			NewUsers:  summary.NewUsers,
			TotalDAU:  summary.TotalDAU,
			PaidUsers: summary.PaidUsers,
		},
		TopPlans:   topPlans,
		TopSources: topSources,
	}, nil
}

// resolveDateRange 解析并校验大盘查询的起止日期（缺省近 30 天，跨度上限 90 天）。
func (u *DashboardUsecase) resolveDateRange(startRaw, endRaw string) (string, string, time.Time, time.Time, error) {
	loc := u.analyticsLocation()
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)

	endDay := today
	if trimmed := strings.TrimSpace(endRaw); trimmed != "" {
		parsed, err := time.ParseInLocation("2006-01-02", trimmed, loc)
		if err != nil {
			return "", "", time.Time{}, time.Time{}, model.NewError(model.ErrorInvalid, "INVALID_DATE_RANGE", "endDate 格式必须为 YYYY-MM-DD")
		}
		endDay = parsed
	}
	startDay := endDay.AddDate(0, 0, -(dashboardDefaultRangeDays - 1))
	if trimmed := strings.TrimSpace(startRaw); trimmed != "" {
		parsed, err := time.ParseInLocation("2006-01-02", trimmed, loc)
		if err != nil {
			return "", "", time.Time{}, time.Time{}, model.NewError(model.ErrorInvalid, "INVALID_DATE_RANGE", "startDate 格式必须为 YYYY-MM-DD")
		}
		startDay = parsed
	}
	if startDay.After(endDay) {
		return "", "", time.Time{}, time.Time{}, model.NewError(model.ErrorInvalid, "INVALID_DATE_RANGE", "startDate 不能晚于 endDate")
	}
	if int(endDay.Sub(startDay).Hours()/24)+1 > dashboardMaxRangeDays {
		return "", "", time.Time{}, time.Time{}, model.NewError(model.ErrorInvalid, "INVALID_DATE_RANGE", "大盘查询日期跨度不能超过 90 天")
	}
	return startDay.Format("2006-01-02"), endDay.Format("2006-01-02"), startDay, endDay.AddDate(0, 0, 1), nil
}

// analyticsLocation 返回配置中的统计业务时区。
func (u *DashboardUsecase) analyticsLocation() *time.Location {
	if u.cfg != nil {
		return u.cfg.Analytics.Location()
	}
	return time.FixedZone("Asia/Shanghai", 8*3600)
}

// computeConversionRate 计算付费转化率百分比（保留两位小数，零除安全返回 0）。
func computeConversionRate(paidUsers, totalDAU int64) float64 {
	if paidUsers <= 0 || totalDAU <= 0 {
		return 0
	}
	rate := (float64(paidUsers) / float64(totalDAU)) * 100
	if rate > 100 {
		rate = 100
	}
	return math.Round(rate*100) / 100
}
