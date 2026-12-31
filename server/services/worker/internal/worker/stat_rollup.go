package worker

import (
	"context"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	"project.com/pkg/redisx"
)

const statRollupInterval = 10 * time.Minute

// statRollupRunner 定期每 10 分钟滚动聚合当日各产品经营大盘数据，并在每日 01:00 固化前日数据至双库汇总表。
type statRollupRunner struct {
	products  *defaultdata.ProductProvider
	manager   *productdata.ProductDBManager
	dashboard *defaultdata.DashboardProvider
	dauStore  *redisx.DAUStore
	location  *time.Location
	logger    *slog.Logger
}

// newStatRollupRunner 创建 Worker 经营大盘定时滚动聚合器。
func newStatRollupRunner(
	products *defaultdata.ProductProvider,
	manager *productdata.ProductDBManager,
	dashboard *defaultdata.DashboardProvider,
	dauStore *redisx.DAUStore,
	location *time.Location,
	logger *slog.Logger,
) *statRollupRunner {
	if logger == nil {
		logger = slog.Default()
	}
	if location == nil {
		location = time.FixedZone("Asia/Shanghai", 8*3600)
	}
	return &statRollupRunner{
		products:  products,
		manager:   manager,
		dashboard: dashboard,
		dauStore:  dauStore,
		location:  location,
		logger:    logger,
	}
}

// Run 启动每 10 分钟滚动聚合循环（并在每日 01:00 固化昨日最终数据），直到上下文取消。
func (r *statRollupRunner) Run(ctx context.Context) error {
	if r == nil || r.products == nil || r.manager == nil || r.dashboard == nil {
		return nil
	}
	ticker := time.NewTicker(statRollupInterval)
	defer ticker.Stop()

	lastFinalizedDay := ""
	r.rollupDates(ctx, r.nowDates(false))
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			now := time.Now().In(r.location)
			todayStr := now.Format("2006-01-02")
			includeYesterday := now.Hour() == 1 && lastFinalizedDay != todayStr
			if includeYesterday {
				lastFinalizedDay = todayStr
			}
			r.rollupDates(ctx, r.nowDates(includeYesterday))
		}
	}
}

// RunOnce 立即聚合今日与昨日的全部已就绪产品经营数据，供 -run-once=rollup:stats 手动补跑与测试调用。
func (r *statRollupRunner) RunOnce(ctx context.Context) (int, error) {
	if r == nil {
		return 0, nil
	}
	return r.rollupDates(ctx, r.nowDates(true)), nil
}

// nowDates 基于业务时区构造待聚合的自然日起止区间列表（当日及可选前日）。
func (r *statRollupRunner) nowDates(includeYesterday bool) []time.Time {
	now := time.Now().In(r.location)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, r.location)
	if includeYesterday {
		return []time.Time{today.AddDate(0, 0, -1), today}
	}
	return []time.Time{today}
}

// rollupDates 遍历所有已就绪产品子库执行指定日期列表的聚合落盘，并同步回写主库 stat_platform_daily。
func (r *statRollupRunner) rollupDates(ctx context.Context, days []time.Time) int {
	totalUpdated := 0
	for _, dayStart := range days {
		dayEnd := dayStart.AddDate(0, 0, 1)
		statDate := dayStart.Format("2006-01-02")
		count, _ := forEachReadyProductDB(ctx, r.products, r.manager, r.logger, "stat_rollup.skip", func(runCtx context.Context, item readyProductItem) (int64, error) {
			redisDAU := r.dauStore.CountDAU(runCtx, item.ID, statDate)
			row, err := productdata.NewDashboardProvider(item.DB.SQLDB()).RollupDay(runCtx, statDate, dayStart, dayEnd, redisDAU)
			if err != nil {
				r.logger.Warn("stat_rollup product failed", "product_id", item.ID, "stat_date", statDate, "error", err)
				return 0, nil
			}
			if err = r.dashboard.UpsertPlatformDaily(runCtx, defaultdata.PlatformDailyStat{
				StatDate:          row.StatDate,
				ProductID:         item.ID,
				NewUsers:          row.NewUsers,
				DAU:               row.DAU,
				PaidOrders:        row.PaidOrders,
				PaidUsers:         row.PaidUsers,
				PaidAmountCents:   row.PaidAmountCents,
				RefundOrders:      row.RefundOrders,
				RefundAmountCents: row.RefundAmountCents,
				NetAmountCents:    row.NetAmountCents,
			}); err != nil {
				r.logger.Warn("stat_rollup platform upsert failed", "product_id", item.ID, "stat_date", statDate, "error", err)
				return 0, nil
			}
			return 1, nil
		})
		totalUpdated += int(count)
	}
	return totalUpdated
}
