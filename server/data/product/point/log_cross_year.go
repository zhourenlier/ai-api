package point

import (
	"context"
	"fmt"
	"time"
)

// CrossYearLogResult 封装跨年无缝分页或单年表查询的结果与年份衔接元数据。
type CrossYearLogResult struct {
	Items             []PointLogRecord
	Total             int
	ResolvedYear      int
	PrevYearAvailable bool
}

// ListCrossYear 支持两种模式查询按年独立物理表 user_point_logs_<YYYY>：
//  1. 当 filter.Year > 0 时严格查询指定单年表，并探测上一年表是否存在且有匹配记录（供前端提示切年）；
//  2. 当 filter.Year <= 0（C 端默认近期视图）时，采用 [当年 Y, 上年 Y-1] 相邻双年表分段偏移分页，
//     保证每年 1 月初跨年无空屏断层，且翻页不重不漏、避免 UNION ALL 全表重排。
func (p *UserPointLogProvider) ListCrossYear(ctx context.Context, filter LogListFilter) (CrossYearLogResult, error) {
	loc := normalizePointLocation(p.loc)
	currentYear := time.Now().In(loc).Year()
	if filter.Year > 0 {
		items, total, err := p.List(ctx, filter)
		if err != nil {
			return CrossYearLogResult{}, err
		}
		prevExists, err := p.hasYearMatchingLogs(ctx, filter.Year-1, filter)
		if err != nil {
			return CrossYearLogResult{}, err
		}
		return CrossYearLogResult{
			Items:             items,
			Total:             total,
			ResolvedYear:      filter.Year,
			PrevYearAvailable: prevExists,
		}, nil
	}

	page, pageSize := normalizeLogPage(filter.Page, filter.PageSize)
	currCount, err := p.countYearLogs(ctx, currentYear, filter)
	if err != nil {
		return CrossYearLogResult{}, err
	}
	prevYear := currentYear - 1
	prevCount, err := p.countYearLogs(ctx, prevYear, filter)
	if err != nil {
		return CrossYearLogResult{}, err
	}
	total := currCount + prevCount
	out := CrossYearLogResult{
		Items:             []PointLogRecord{},
		Total:             total,
		ResolvedYear:      currentYear,
		PrevYearAvailable: prevCount > 0,
	}
	if total == 0 {
		return out, nil
	}

	offset := (page - 1) * pageSize
	if offset >= total {
		return out, nil
	}
	if offset+pageSize <= currCount {
		items, err := p.fetchYearSlice(ctx, currentYear, filter, pageSize, offset)
		if err != nil {
			return CrossYearLogResult{}, err
		}
		out.Items = items
		return out, nil
	}
	if offset >= currCount {
		items, err := p.fetchYearSlice(ctx, prevYear, filter, pageSize, offset-currCount)
		if err != nil {
			return CrossYearLogResult{}, err
		}
		out.Items = items
		return out, nil
	}

	takeCurr := currCount - offset
	currItems, err := p.fetchYearSlice(ctx, currentYear, filter, takeCurr, offset)
	if err != nil {
		return CrossYearLogResult{}, err
	}
	prevItems, err := p.fetchYearSlice(ctx, prevYear, filter, pageSize-takeCurr, 0)
	if err != nil {
		return CrossYearLogResult{}, err
	}
	out.Items = append(currItems, prevItems...)
	return out, nil
}

// countYearLogs 统计指定自然年独立表中满足筛选条件的记录数；表不存在时返回 0。
func (p *UserPointLogProvider) countYearLogs(ctx context.Context, year int, filter LogListFilter) (int, error) {
	tableName, err := YearlyPointLogTableName(year)
	if err != nil {
		return 0, nil
	}
	exists, err := p.tableExists(ctx, year, tableName)
	if err != nil || !exists {
		return 0, err
	}
	whereSQL, args := buildLogListWhere(filter)
	rows, err := p.client.QueryContext(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM "%s"%s`, tableName, whereSQL), args...)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	var total int
	if rows.Next() {
		if scanErr := rows.Scan(&total); scanErr != nil {
			return 0, scanErr
		}
	}
	return total, rows.Err()
}

// hasYearMatchingLogs 使用 EXISTS 快速探测目标自然年表中是否存在至少一条匹配记录。
func (p *UserPointLogProvider) hasYearMatchingLogs(ctx context.Context, year int, filter LogListFilter) (bool, error) {
	tableName, err := YearlyPointLogTableName(year)
	if err != nil {
		return false, nil
	}
	exists, err := p.tableExists(ctx, year, tableName)
	if err != nil || !exists {
		return false, err
	}
	whereSQL, args := buildLogListWhere(filter)
	rows, err := p.client.QueryContext(ctx, fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM "%s"%s LIMIT 1)`, tableName, whereSQL), args...)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	var found bool
	if rows.Next() {
		if scanErr := rows.Scan(&found); scanErr != nil {
			return false, scanErr
		}
	}
	return found, rows.Err()
}

// fetchYearSlice 从指定自然年独立表中按精确 LIMIT / OFFSET 读取单段流水切片并标注所属年份。
func (p *UserPointLogProvider) fetchYearSlice(
	ctx context.Context,
	year int,
	filter LogListFilter,
	limit, offset int,
) ([]PointLogRecord, error) {
	if limit <= 0 {
		return []PointLogRecord{}, nil
	}
	tableName, err := YearlyPointLogTableName(year)
	if err != nil {
		return []PointLogRecord{}, nil
	}
	whereSQL, args := buildLogListWhere(filter)
	queryArgs := append(append([]any{}, args...), limit, offset)
	selectSQL := fmt.Sprintf(
		`SELECT "id", "user_id", "op_id", "bucket_id", "point_type", "biz_type", "direction",
		        "points_centi", "bucket_balance_after_centi", "idempotency_key",
		        "scene", "remark", "operator_type", "operator_id", "created_at"
		 FROM "%s"%s
		 ORDER BY "created_at" DESC, "id" DESC
		 LIMIT $%d OFFSET $%d`,
		tableName, whereSQL, len(args)+1, len(args)+2,
	)
	rows, err := p.client.QueryContext(ctx, selectSQL, queryArgs...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	items := make([]PointLogRecord, 0, limit)
	for rows.Next() {
		rec := PointLogRecord{Year: year}
		if scanErr := rows.Scan(
			&rec.ID,
			&rec.UserID,
			&rec.OpID,
			&rec.BucketID,
			&rec.PointType,
			&rec.BizType,
			&rec.Direction,
			&rec.PointsCenti,
			&rec.BucketBalanceAfterCenti,
			&rec.IdempotencyKey,
			&rec.Scene,
			&rec.Remark,
			&rec.OperatorType,
			&rec.OperatorID,
			&rec.CreatedAt,
		); scanErr != nil {
			return nil, scanErr
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

// normalizeLogPage 归一化积分流水查询的页码与单页上限（默认第 1 页、每页 20 条、最大 100 条）。
func normalizeLogPage(page, pageSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	return page, pageSize
}
