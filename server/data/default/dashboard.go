package data

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// PlatformDailyStat 表示主库 stat_platform_daily 的单产品单日经营汇总记录。
type PlatformDailyStat struct {
	StatDate          string
	ProductID         int
	ProductKey        string
	ProductName       string
	NewUsers          int64
	DAU               int64
	PaidOrders        int64
	PaidUsers         int64
	PaidAmountCents   int64
	RefundOrders      int64
	RefundAmountCents int64
	NetAmountCents    int64
}

// DashboardProvider 独占主库 stat_platform_daily 表的幂等写入与按授权产品范围的聚合查询。
type DashboardProvider struct{ data *Data }

// NewDashboardProvider 创建主库平台大盘数据访问 Provider。
func NewDashboardProvider(data *Data) *DashboardProvider {
	return &DashboardProvider{data: data}
}

// UpsertPlatformDaily 幂等写入或刷新指定产品在某自然日的平台汇总快照。
func (p *DashboardProvider) UpsertPlatformDaily(ctx context.Context, row PlatformDailyStat) error {
	db := p.data.SQLDB()
	if db == nil {
		return fmt.Errorf("master sql db unavailable")
	}
	_, err := db.ExecContext(ctx, `
		INSERT INTO stat_platform_daily (
			stat_date, product_id, new_users, dau, paid_orders, paid_users,
			paid_amount_cents, refund_orders, refund_amount_cents, net_amount_cents, updated_at
		) VALUES ($1::date, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (stat_date, product_id) DO UPDATE SET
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
		row.StatDate, row.ProductID, row.NewUsers, row.DAU, row.PaidOrders, row.PaidUsers,
		row.PaidAmountCents, row.RefundOrders, row.RefundAmountCents, row.NetAmountCents, time.Now(),
	)
	return err
}

// ListPlatformDaily 按日期区间与可选授权产品 ID 列表查询主库平台级每日汇总明细（自动关联产品名称）。
func (p *DashboardProvider) ListPlatformDaily(ctx context.Context, startDate, endDate string, allowedProductIDs []int) ([]PlatformDailyStat, error) {
	if allowedProductIDs != nil && len(allowedProductIDs) == 0 {
		return []PlatformDailyStat{}, nil
	}
	db := p.data.SQLDB()
	if db == nil {
		return nil, fmt.Errorf("master sql db unavailable")
	}
	args := []any{startDate, endDate}
	filterClause := ""
	if allowedProductIDs != nil {
		placeholders := make([]string, 0, len(allowedProductIDs))
		for _, pid := range allowedProductIDs {
			args = append(args, pid)
			placeholders = append(placeholders, fmt.Sprintf("$%d", len(args)))
		}
		filterClause = fmt.Sprintf(" AND s.product_id IN (%s)", strings.Join(placeholders, ","))
	}
	query := fmt.Sprintf(`
		SELECT TO_CHAR(s.stat_date, 'YYYY-MM-DD') AS stat_date,
		       s.product_id,
		       COALESCE(p.product_key, ''),
		       COALESCE(p.name, ''),
		       s.new_users, s.dau, s.paid_orders, s.paid_users,
		       s.paid_amount_cents, s.refund_orders, s.refund_amount_cents, s.net_amount_cents
		FROM stat_platform_daily s
		LEFT JOIN products p ON p.id = s.product_id
		WHERE s.stat_date >= $1::date AND s.stat_date <= $2::date %s
		ORDER BY s.stat_date ASC, s.product_id ASC
	`, filterClause)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var result []PlatformDailyStat
	for rows.Next() {
		var item PlatformDailyStat
		if err = rows.Scan(
			&item.StatDate, &item.ProductID, &item.ProductKey, &item.ProductName,
			&item.NewUsers, &item.DAU, &item.PaidOrders, &item.PaidUsers,
			&item.PaidAmountCents, &item.RefundOrders, &item.RefundAmountCents, &item.NetAmountCents,
		); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
