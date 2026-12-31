package product

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	sharedmodel "project.com/model"
)

// DailyOverviewRow 表示产品子库 stat_daily_overview 的单日经营汇总数据。
type DailyOverviewRow struct {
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

// DailyPlanRow 表示产品子库 stat_daily_plan 的单日单套餐汇总数据。
type DailyPlanRow struct {
	StatDate          string
	PlanID            int
	PlanType          int
	PlanName          string
	PaidOrders        int64
	PaidAmountCents   int64
	RefundOrders      int64
	RefundAmountCents int64
}

// TopSourceRow 表示产品子库指定日期区间内的推广渠道转化聚合数据。
type TopSourceRow struct {
	SourceID        int
	SourceCode      string
	UniqueDevices   int64
	PaidOrders      int64
	PaidAmountCents int64
}

// DashboardProvider 封装产品子库经营大盘日汇总表的计算、幂等 Upsert 与只读查询。
type DashboardProvider struct{ db *sql.DB }

// NewDashboardProvider 基于产品子库数据库连接池创建大盘数据 Provider。
func NewDashboardProvider(db *sql.DB) *DashboardProvider {
	return &DashboardProvider{db: db}
}

// RollupDay 计算并幂等落盘指定自然日（dayStart ~ dayEnd）的单产品总览与套餐汇总数据，返回当日总览快照。
func (p *DashboardProvider) RollupDay(ctx context.Context, statDate string, dayStart, dayEnd time.Time, redisDAU int64) (DailyOverviewRow, error) {
	if p == nil || p.db == nil {
		return DailyOverviewRow{}, fmt.Errorf("product sql db unavailable")
	}
	row := DailyOverviewRow{StatDate: statDate}

	var dbActiveUsers int64
	if err := p.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM users WHERE created_at >= $1 AND created_at < $2) AS new_users,
			(SELECT COUNT(*) FROM users WHERE (last_login_at >= $1 AND last_login_at < $2) OR (created_at >= $1 AND created_at < $2)) AS active_users
	`, dayStart, dayEnd).Scan(&row.NewUsers, &dbActiveUsers); err != nil {
		return row, err
	}
	row.DAU = redisDAU
	if dbActiveUsers > row.DAU {
		row.DAU = dbActiveUsers
	}

	if err := p.db.QueryRowContext(ctx, `
		SELECT COUNT(*), COUNT(DISTINCT user_id), COALESCE(SUM(paid_cents), 0)
		FROM orders
		WHERE paid_at >= $1 AND paid_at < $2
	`, dayStart, dayEnd).Scan(&row.PaidOrders, &row.PaidUsers, &row.PaidAmountCents); err != nil {
		return row, err
	}

	if err := p.db.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(refund_cents), 0)
		FROM order_refunds
		WHERE status = $1 AND refunded_at >= $2 AND refunded_at < $3
	`, sharedmodel.OrderRefundStatusSucceeded, dayStart, dayEnd).Scan(&row.RefundOrders, &row.RefundAmountCents); err != nil {
		return row, err
	}
	row.NetAmountCents = row.PaidAmountCents - row.RefundAmountCents

	if err := p.upsertOverview(ctx, row); err != nil {
		return row, err
	}
	if err := p.rollupPlans(ctx, statDate, dayStart, dayEnd); err != nil {
		return row, err
	}
	return row, nil
}

// upsertOverview 幂等写入或刷新产品子库 stat_daily_overview 单日汇总行。
func (p *DashboardProvider) upsertOverview(ctx context.Context, row DailyOverviewRow) error {
	_, err := p.db.ExecContext(ctx, `
		INSERT INTO stat_daily_overview (
			stat_date, new_users, dau, paid_orders, paid_users,
			paid_amount_cents, refund_orders, refund_amount_cents, net_amount_cents, updated_at
		) VALUES ($1::date, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (stat_date) DO UPDATE SET
			new_users           = EXCLUDED.new_users,
			dau                 = EXCLUDED.dau,
			paid_orders         = EXCLUDED.paid_orders,
			paid_users          = EXCLUDED.paid_users,
			paid_amount_cents   = EXCLUDED.paid_amount_cents,
			refund_orders       = EXCLUDED.refund_orders,
			refund_amount_cents = EXCLUDED.refund_amount_cents,
			net_amount_cents    = EXCLUDED.net_amount_cents,
			updated_at          = EXCLUDED.updated_at
	`,
		row.StatDate, row.NewUsers, row.DAU, row.PaidOrders, row.PaidUsers,
		row.PaidAmountCents, row.RefundOrders, row.RefundAmountCents, row.NetAmountCents, time.Now(),
	)
	return err
}

// rollupPlans 按套餐聚合指定自然日的支付与退款金额并幂等写入 stat_daily_plan。
func (p *DashboardProvider) rollupPlans(ctx context.Context, statDate string, dayStart, dayEnd time.Time) error {
	rows, err := p.db.QueryContext(ctx, `
		WITH paid AS (
			SELECT plan_id, MAX(plan_type) AS plan_type, MAX(plan_name) AS plan_name,
			       COUNT(*) AS paid_orders, COALESCE(SUM(paid_cents), 0) AS paid_amount_cents
			FROM orders
			WHERE paid_at >= $1 AND paid_at < $2
			GROUP BY plan_id
		),
		refunded AS (
			SELECT o.plan_id, MAX(o.plan_type) AS plan_type, MAX(o.plan_name) AS plan_name,
			       COUNT(*) AS refund_orders, COALESCE(SUM(r.refund_cents), 0) AS refund_amount_cents
			FROM order_refunds r
			JOIN orders o ON o.id = r.order_id
			WHERE r.status = $3 AND r.refunded_at >= $1 AND r.refunded_at < $2
			GROUP BY o.plan_id
		)
		SELECT COALESCE(p.plan_id, r.plan_id) AS plan_id,
		       COALESCE(p.plan_type, r.plan_type, 0) AS plan_type,
		       COALESCE(p.plan_name, r.plan_name, '') AS plan_name,
		       COALESCE(p.paid_orders, 0),
		       COALESCE(p.paid_amount_cents, 0),
		       COALESCE(r.refund_orders, 0),
		       COALESCE(r.refund_amount_cents, 0)
		FROM paid p
		FULL OUTER JOIN refunded r ON r.plan_id = p.plan_id
	`, dayStart, dayEnd, sharedmodel.OrderRefundStatusSucceeded)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	var plans []DailyPlanRow
	for rows.Next() {
		var item DailyPlanRow
		item.StatDate = statDate
		if err = rows.Scan(&item.PlanID, &item.PlanType, &item.PlanName, &item.PaidOrders, &item.PaidAmountCents, &item.RefundOrders, &item.RefundAmountCents); err != nil {
			return err
		}
		plans = append(plans, item)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	now := time.Now()
	for _, item := range plans {
		if _, err = p.db.ExecContext(ctx, `
			INSERT INTO stat_daily_plan (
				stat_date, plan_id, plan_type, plan_name,
				paid_orders, paid_amount_cents, refund_orders, refund_amount_cents, updated_at
			) VALUES ($1::date, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (stat_date, plan_id) DO UPDATE SET
				plan_type           = EXCLUDED.plan_type,
				plan_name           = EXCLUDED.plan_name,
				paid_orders         = EXCLUDED.paid_orders,
				paid_amount_cents   = EXCLUDED.paid_amount_cents,
				refund_orders       = EXCLUDED.refund_orders,
				refund_amount_cents = EXCLUDED.refund_amount_cents,
				updated_at          = EXCLUDED.updated_at
		`, item.StatDate, item.PlanID, item.PlanType, item.PlanName, item.PaidOrders, item.PaidAmountCents, item.RefundOrders, item.RefundAmountCents, now); err != nil {
			return err
		}
	}
	return nil
}

// ListOverview 按日期区间查询产品子库每日经营汇总记录。
func (p *DashboardProvider) ListOverview(ctx context.Context, startDate, endDate string) ([]DailyOverviewRow, error) {
	if p == nil || p.db == nil {
		return nil, fmt.Errorf("product sql db unavailable")
	}
	rows, err := p.db.QueryContext(ctx, `
		SELECT TO_CHAR(stat_date, 'YYYY-MM-DD'),
		       new_users, dau, paid_orders, paid_users,
		       paid_amount_cents, refund_orders, refund_amount_cents, net_amount_cents
		FROM stat_daily_overview
		WHERE stat_date >= $1::date AND stat_date <= $2::date
		ORDER BY stat_date ASC
	`, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var result []DailyOverviewRow
	for rows.Next() {
		var item DailyOverviewRow
		if err = rows.Scan(
			&item.StatDate, &item.NewUsers, &item.DAU, &item.PaidOrders, &item.PaidUsers,
			&item.PaidAmountCents, &item.RefundOrders, &item.RefundAmountCents, &item.NetAmountCents,
		); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// ListTopPlans 按日期区间聚合套餐净营收与订单数 Top N 排行。
func (p *DashboardProvider) ListTopPlans(ctx context.Context, startDate, endDate string, limit int) ([]DailyPlanRow, error) {
	if p == nil || p.db == nil {
		return nil, fmt.Errorf("product sql db unavailable")
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	rows, err := p.db.QueryContext(ctx, `
		SELECT plan_id, MAX(plan_type), MAX(plan_name),
		       SUM(paid_orders), SUM(paid_amount_cents), SUM(refund_orders), SUM(refund_amount_cents)
		FROM stat_daily_plan
		WHERE stat_date >= $1::date AND stat_date <= $2::date
		GROUP BY plan_id
		ORDER BY SUM(paid_amount_cents) DESC, SUM(paid_orders) DESC
		LIMIT $3
	`, startDate, endDate, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var result []DailyPlanRow
	for rows.Next() {
		var item DailyPlanRow
		if err = rows.Scan(&item.PlanID, &item.PlanType, &item.PlanName, &item.PaidOrders, &item.PaidAmountCents, &item.RefundOrders, &item.RefundAmountCents); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// ListTopSources 联合现有推广渠道统计与订单归因表计算指定时间区间渠道转化 Top N 排行。
func (p *DashboardProvider) ListTopSources(ctx context.Context, startDate, endDate string, rangeStart, rangeEnd time.Time, limit int) ([]TopSourceRow, error) {
	if p == nil || p.db == nil {
		return nil, fmt.Errorf("product sql db unavailable")
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	rows, err := p.db.QueryContext(ctx, `
		WITH uv AS (
			SELECT source_id, COALESCE(SUM(unique_device_count), 0) AS unique_devices
			FROM source_daily_stats
			WHERE stat_date >= $1::date AND stat_date <= $2::date
			GROUP BY source_id
		),
		ord AS (
			SELECT e.source_id, COUNT(*) AS paid_orders, COALESCE(SUM(o.paid_cents), 0) AS paid_amount_cents
			FROM order_extras e
			JOIN orders o ON o.id = e.order_id
			WHERE e.source_id > 0 AND o.paid_at >= $3 AND o.paid_at < $4
			GROUP BY e.source_id
		)
		SELECT s.id, s.name, COALESCE(uv.unique_devices, 0), COALESCE(ord.paid_orders, 0), COALESCE(ord.paid_amount_cents, 0)
		FROM sources s
		LEFT JOIN uv ON uv.source_id = s.id
		LEFT JOIN ord ON ord.source_id = s.id
		WHERE COALESCE(uv.unique_devices, 0) > 0 OR COALESCE(ord.paid_orders, 0) > 0
		ORDER BY COALESCE(ord.paid_amount_cents, 0) DESC, COALESCE(uv.unique_devices, 0) DESC
		LIMIT $5
	`, startDate, endDate, rangeStart, rangeEnd, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var result []TopSourceRow
	for rows.Next() {
		var item TopSourceRow
		if err = rows.Scan(&item.SourceID, &item.SourceCode, &item.UniqueDevices, &item.PaidOrders, &item.PaidAmountCents); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
