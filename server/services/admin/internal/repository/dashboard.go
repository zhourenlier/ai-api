package repository

import (
	"context"
	"time"

	data "project.com/data/default"
	productdata "project.com/data/product"
	"project.com/services/admin/model"
)

// DashboardRange 封装大盘统计查询的日期字符串与起止时间戳范围。
type DashboardRange struct {
	StartDate  string
	EndDate    string
	RangeStart time.Time
	RangeEnd   time.Time
}

// DashboardRepository 定义平台全局大盘与单产品经营大盘的只读数据访问接口。
type DashboardRepository interface {
	ListPlatformDaily(ctx context.Context, startDate, endDate string, allowedProductIDs []int) ([]data.PlatformDailyStat, error)
	ListProductOverview(ctx context.Context, productID int, startDate, endDate string) ([]model.DashboardTrendItem, error)
	ListProductTopPlans(ctx context.Context, productID int, startDate, endDate string, limit int) ([]model.DashboardPlanRankItem, error)
	ListProductTopSources(ctx context.Context, productID int, dateRange DashboardRange, limit int) ([]model.DashboardSourceRankItem, error)
}

type dashboardRepository struct {
	master  *data.DashboardProvider
	manager *productdata.ProductDBManager
}

// NewDashboardRepository 创建双库经营大盘只读仓储。
func NewDashboardRepository(master *data.DashboardProvider, manager *productdata.ProductDBManager) DashboardRepository {
	return &dashboardRepository{master: master, manager: manager}
}

// ListPlatformDaily 按授权产品范围查询主库 stat_platform_daily 区间明细。
func (r *dashboardRepository) ListPlatformDaily(ctx context.Context, startDate, endDate string, allowedProductIDs []int) ([]data.PlatformDailyStat, error) {
	items, err := r.master.ListPlatformDaily(ctx, startDate, endDate, allowedProductIDs)
	if err != nil {
		return nil, mapInternalError(err)
	}
	return items, nil
}

// ListProductOverview 查询指定产品子库的每日经营汇总趋势。
func (r *dashboardRepository) ListProductOverview(ctx context.Context, productID int, startDate, endDate string) ([]model.DashboardTrendItem, error) {
	db, err := OpenProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, err
	}
	rows, err := productdata.NewDashboardProvider(db.SQLDB()).ListOverview(ctx, startDate, endDate)
	if err != nil {
		return nil, mapInternalError(err)
	}
	result := make([]model.DashboardTrendItem, 0, len(rows))
	for _, row := range rows {
		result = append(result, model.DashboardTrendItem{
			StatDate:          row.StatDate,
			NewUsers:          row.NewUsers,
			DAU:               row.DAU,
			PaidOrders:        row.PaidOrders,
			PaidUsers:         row.PaidUsers,
			PaidAmountCents:   row.PaidAmountCents,
			RefundOrders:      row.RefundOrders,
			RefundAmountCents: row.RefundAmountCents,
			NetAmountCents:    row.NetAmountCents,
		})
	}
	return result, nil
}

// ListProductTopPlans 查询指定产品子库区间内套餐营收 Top N 排行。
func (r *dashboardRepository) ListProductTopPlans(ctx context.Context, productID int, startDate, endDate string, limit int) ([]model.DashboardPlanRankItem, error) {
	db, err := OpenProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, err
	}
	rows, err := productdata.NewDashboardProvider(db.SQLDB()).ListTopPlans(ctx, startDate, endDate, limit)
	if err != nil {
		return nil, mapInternalError(err)
	}
	result := make([]model.DashboardPlanRankItem, 0, len(rows))
	for _, row := range rows {
		result = append(result, model.DashboardPlanRankItem{
			PlanID:            row.PlanID,
			PlanType:          row.PlanType,
			PlanName:          row.PlanName,
			PaidOrders:        row.PaidOrders,
			PaidAmountCents:   row.PaidAmountCents,
			RefundOrders:      row.RefundOrders,
			RefundAmountCents: row.RefundAmountCents,
			NetAmountCents:    row.PaidAmountCents - row.RefundAmountCents,
		})
	}
	return result, nil
}

// ListProductTopSources 查询指定产品子库区间内推广渠道转化 Top N 排行。
func (r *dashboardRepository) ListProductTopSources(ctx context.Context, productID int, dateRange DashboardRange, limit int) ([]model.DashboardSourceRankItem, error) {
	db, err := OpenProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, err
	}
	rows, err := productdata.NewDashboardProvider(db.SQLDB()).ListTopSources(ctx, dateRange.StartDate, dateRange.EndDate, dateRange.RangeStart, dateRange.RangeEnd, limit)
	if err != nil {
		return nil, mapInternalError(err)
	}
	result := make([]model.DashboardSourceRankItem, 0, len(rows))
	for _, row := range rows {
		result = append(result, model.DashboardSourceRankItem{
			SourceID:        row.SourceID,
			SourceCode:      row.SourceCode,
			UniqueDevices:   row.UniqueDevices,
			PaidOrders:      row.PaidOrders,
			PaidAmountCents: row.PaidAmountCents,
		})
	}
	return result, nil
}
