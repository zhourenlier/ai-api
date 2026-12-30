package point

import (
	"context"
	stdsql "database/sql"
	"fmt"
	"strings"
	"time"

	"project.com/data/product/ent"
	sharedmodel "project.com/model"
)

// PointLogRecord 表示按年独立物理分表 user_point_logs_<YYYY> 中的单条积分变动明细记录。
type PointLogRecord struct {
	Year                    int
	ID                      int
	UserID                  int
	OpID                    int
	BucketID                int
	PointType               int
	BizType                 int
	Direction               int
	PointsCenti             int64
	BucketBalanceAfterCenti int64
	IdempotencyKey          string
	Scene                   string
	Remark                  string
	OperatorType            int
	OperatorID              int
	CreatedAt               time.Time
}

// LogCreateInput 封装写入按年独立物理表 user_point_logs_<YYYY> 的单条流水参数。
type LogCreateInput struct {
	UserID                  int
	OpID                    int
	BucketID                int
	PointType               int
	BizType                 int
	Direction               int
	PointsCenti             int64
	BucketBalanceAfterCenti int64
	IdempotencyKey          string
	Scene                   string
	Remark                  string
	OperatorType            int
	OperatorID              int
	CreatedAt               time.Time
}

// LogListFilter 定义按目标年份物理表、用户、业务类型、方向与幂等键查询积分流水的筛选条件。
type LogListFilter struct {
	Year           int
	UserID         int
	BizType        int
	Direction      int
	IdempotencyKey string
	Page           int
	PageSize       int
}

// UserPointLogProvider 封装按年独立物理分表 user_point_logs_<YYYY> 的同事务追加写入、单年表分页查询与跨年桶到期汇总。
type UserPointLogProvider struct {
	client *ent.Client
	sqlDB  *stdsql.DB
	loc    *time.Location
}

// NewUserPointLogProvider 基于产品子库 Ent 客户端（或事务客户端）与底层连接池构造会员积分记录 Provider。
func NewUserPointLogProvider(client *ent.Client, sqlDB ...*stdsql.DB) *UserPointLogProvider {
	var pool *stdsql.DB
	if len(sqlDB) > 0 {
		pool = sqlDB[0]
	}
	return &UserPointLogProvider{
		client: client,
		sqlDB:  pool,
		loc:    normalizePointLocation(nil),
	}
}

// WithLocation 为当前积分流水 Provider 指定按年分表路由与缺省查询年份所使用的业务时区。
func (p *UserPointLogProvider) WithLocation(loc *time.Location) *UserPointLogProvider {
	p.loc = normalizePointLocation(loc)
	return p
}

// Append 按 CreatedAt 所属业务时区自然年定位独立物理表 user_point_logs_<YYYY>，并在当前 Ent 事务内原子写入单条积分流水。
func (p *UserPointLogProvider) Append(ctx context.Context, input LogCreateInput) error {
	if input.PointsCenti <= 0 {
		return nil
	}
	createdAt := input.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	loc := normalizePointLocation(p.loc)
	year := createdAt.In(loc).Year()
	tableName, err := YearlyPointLogTableName(year)
	if err != nil {
		return err
	}
	if err := ensureYearlyTableBeforeWrite(ctx, p.sqlDB, year); err != nil {
		return err
	}
	insertSQL := fmt.Sprintf(
		`INSERT INTO "%s" (
			"user_id", "op_id", "bucket_id", "point_type", "biz_type", "direction",
			"points_centi", "bucket_balance_after_centi", "idempotency_key",
			"scene", "remark", "operator_type", "operator_id", "created_at"
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		tableName,
	)
	_, err = p.client.ExecContext(
		ctx,
		insertSQL,
		input.UserID,
		input.OpID,
		input.BucketID,
		input.PointType,
		input.BizType,
		input.Direction,
		input.PointsCenti,
		input.BucketBalanceAfterCenti,
		strings.TrimSpace(input.IdempotencyKey),
		strings.TrimSpace(input.Scene),
		strings.TrimSpace(input.Remark),
		normalizeOperatorType(input.OperatorType),
		input.OperatorID,
		createdAt,
	)
	return err
}

// List 按指定年份（未传时默认取业务时区当年）查询对应独立物理表 user_point_logs_<YYYY>；若该年份表尚未创建则优雅返回空列表。
func (p *UserPointLogProvider) List(ctx context.Context, filter LogListFilter) ([]PointLogRecord, int, error) {
	loc := normalizePointLocation(p.loc)
	year := filter.Year
	if year <= 0 {
		year = time.Now().In(loc).Year()
	}
	tableName, err := YearlyPointLogTableName(year)
	if err != nil {
		return []PointLogRecord{}, 0, nil
	}
	exists, err := p.tableExists(ctx, year, tableName)
	if err != nil {
		return nil, 0, err
	}
	if !exists {
		return []PointLogRecord{}, 0, nil
	}

	whereSQL, args := buildLogListWhere(filter)
	countSQL := fmt.Sprintf(`SELECT COUNT(*) FROM "%s"%s`, tableName, whereSQL)
	countRows, err := p.client.QueryContext(ctx, countSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	var total int
	if countRows.Next() {
		if scanErr := countRows.Scan(&total); scanErr != nil {
			_ = countRows.Close()
			return nil, 0, scanErr
		}
	}
	_ = countRows.Close()
	if total == 0 {
		return []PointLogRecord{}, 0, nil
	}

	page := filter.Page
	if page <= 0 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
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
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	items := make([]PointLogRecord, 0, pageSize)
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
			return nil, 0, scanErr
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// SumBucketExpiredCenti 按桶创建年份至当前年份遍历已存在的独立年度表，汇总指定临时积分桶已记录的自然到期失效总额。
func (p *UserPointLogProvider) SumBucketExpiredCenti(
	ctx context.Context,
	userID, bucketID int,
	bucketCreatedAt, now time.Time,
) (int64, error) {
	loc := normalizePointLocation(p.loc)
	startYear := bucketCreatedAt.In(loc).Year()
	endYear := now.In(loc).Year()
	if endYear < startYear {
		endYear = startYear
	}
	var total int64
	for year := startYear; year <= endYear; year++ {
		tableName, err := YearlyPointLogTableName(year)
		if err != nil {
			continue
		}
		exists, err := p.tableExists(ctx, year, tableName)
		if err != nil {
			return 0, err
		}
		if !exists {
			continue
		}
		sumSQL := fmt.Sprintf(
			`SELECT COALESCE(SUM("points_centi"), 0)
			 FROM "%s"
			 WHERE "user_id" = $1 AND "bucket_id" = $2 AND "biz_type" = $3 AND "direction" = $4 AND "created_at" >= $5`,
			tableName,
		)
		rows, qErr := p.client.QueryContext(
			ctx,
			sumSQL,
			userID,
			bucketID,
			sharedmodel.PointBizExpire,
			sharedmodel.PointDirectionOut,
			bucketCreatedAt,
		)
		if qErr != nil {
			return 0, qErr
		}
		var sub int64
		if rows.Next() {
			if scanErr := rows.Scan(&sub); scanErr != nil {
				_ = rows.Close()
				return 0, scanErr
			}
		}
		_ = rows.Close()
		total += sub
	}
	return total, nil
}

// tableExists 优先复用进程内已确认的年度表缓存；未命中时再查询 pg_class 并在确认存在后回填缓存，消除稳态读路径元数据往返。
func (p *UserPointLogProvider) tableExists(ctx context.Context, year int, tableName string) (bool, error) {
	if p.sqlDB != nil {
		if _, ok := verifiedYearlyLogTables.Load(yearlyCacheKey(p.sqlDB, year)); ok {
			return true, nil
		}
	}
	rows, err := p.client.QueryContext(
		ctx,
		`SELECT EXISTS (
			SELECT 1
			FROM pg_class c
			JOIN pg_namespace ns ON c.relnamespace = ns.oid
			WHERE ns.nspname = current_schema()
			  AND c.relname = $1
			  AND c.relkind = 'r'
		)`,
		tableName,
	)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	var exists bool
	if rows.Next() {
		if scanErr := rows.Scan(&exists); scanErr != nil {
			return false, scanErr
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	if exists && p.sqlDB != nil {
		verifiedYearlyLogTables.Store(yearlyCacheKey(p.sqlDB, year), true)
	}
	return exists, nil
}

// buildLogListWhere 按非空过滤条件构建参数化 WHERE 子句与绑定参数切片。
func buildLogListWhere(filter LogListFilter) (string, []any) {
	clauses := make([]string, 0, 4)
	args := make([]any, 0, 4)
	if filter.UserID > 0 {
		args = append(args, filter.UserID)
		clauses = append(clauses, fmt.Sprintf(`"user_id" = $%d`, len(args)))
	}
	if filter.BizType > 0 {
		args = append(args, filter.BizType)
		clauses = append(clauses, fmt.Sprintf(`"biz_type" = $%d`, len(args)))
	}
	if filter.Direction > 0 {
		args = append(args, filter.Direction)
		clauses = append(clauses, fmt.Sprintf(`"direction" = $%d`, len(args)))
	}
	if key := strings.TrimSpace(filter.IdempotencyKey); key != "" {
		args = append(args, key)
		clauses = append(clauses, fmt.Sprintf(`"idempotency_key" = $%d`, len(args)))
	}
	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}
