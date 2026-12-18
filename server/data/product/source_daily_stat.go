package product

import (
	"context"
	stdsql "database/sql"
	"fmt"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/sourcedailystat"
)

// SourceDailyStatFilter 描述按日期区间、渠道与整数事件类型查询日汇总记录的筛选条件。
type SourceDailyStatFilter struct {
	StartDate string
	EndDate   string
	SourceID  int
	EventType int
}

// SourceDailyStatProvider 封装单个产品子库 source_daily_stats 表的原子行锁累加、范围查询与分批清理能力。
type SourceDailyStatProvider struct {
	client *ent.Client
	sqlDB  *stdsql.DB
}

// IncrementTotal 在当前事务中通过 ON CONFLICT 原子累加 PV（+1）并持有该汇总行排他行锁，作为无 Redis UV 判重的并发序列化屏障。
func (p *SourceDailyStatProvider) IncrementTotal(ctx context.Context, statDate time.Time, sourceID, eventType int, updatedAt time.Time) error {
	now := updatedAt
	if now.IsZero() {
		now = time.Now()
	}
	dateOnly := normalizeDateOnly(statDate)
	return p.client.SourceDailyStat.Create().
		SetStatDate(dateOnly).
		SetSourceID(sourceID).
		SetEventType(eventType).
		SetTotalCount(1).
		SetUniqueDeviceCount(0).
		SetCreatedAt(now).
		SetUpdatedAt(now).
		OnConflict(sql.ConflictColumns(
			sourcedailystat.FieldStatDate,
			sourcedailystat.FieldSourceID,
			sourcedailystat.FieldEventType,
		)).
		Update(func(u *ent.SourceDailyStatUpsert) {
			u.AddTotalCount(1)
			u.SetUpdatedAt(now)
		}).
		Exec(ctx)
}

// IncrementUnique 在同事务已持有汇总行锁的前提下将去重设备数 UV 原子加 1。
func (p *SourceDailyStatProvider) IncrementUnique(ctx context.Context, statDate time.Time, sourceID, eventType int, updatedAt time.Time) error {
	now := updatedAt
	if now.IsZero() {
		now = time.Now()
	}
	dateOnly := normalizeDateOnly(statDate)
	return p.client.SourceDailyStat.Update().
		Where(
			sourcedailystat.StatDateEQ(dateOnly),
			sourcedailystat.SourceIDEQ(sourceID),
			sourcedailystat.EventTypeEQ(eventType),
		).
		AddUniqueDeviceCount(1).
		SetUpdatedAt(now).
		Exec(ctx)
}

// List 按日期范围及可选渠道、事件类型查询每日汇总明细，按日期倒序、渠道升序、事件升序排列。
func (p *SourceDailyStatProvider) List(ctx context.Context, filter SourceDailyStatFilter) ([]*ent.SourceDailyStat, error) {
	query := p.client.SourceDailyStat.Query()
	if filter.StartDate != "" {
		parsed, err := time.Parse("2006-01-02", filter.StartDate)
		if err != nil {
			return nil, fmt.Errorf("invalid start date %q: %w", filter.StartDate, err)
		}
		query = query.Where(sourcedailystat.StatDateGTE(parsed))
	}
	if filter.EndDate != "" {
		parsed, err := time.Parse("2006-01-02", filter.EndDate)
		if err != nil {
			return nil, fmt.Errorf("invalid end date %q: %w", filter.EndDate, err)
		}
		query = query.Where(sourcedailystat.StatDateLTE(parsed))
	}
	if filter.SourceID > 0 {
		query = query.Where(sourcedailystat.SourceIDEQ(filter.SourceID))
	}
	if filter.EventType > 0 {
		query = query.Where(sourcedailystat.EventTypeEQ(filter.EventType))
	}
	return query.Order(
		ent.Desc(sourcedailystat.FieldStatDate),
		ent.Asc(sourcedailystat.FieldSourceID),
		ent.Asc(sourcedailystat.FieldEventType),
	).All(ctx)
}

// ExistsBySourceID 判断指定渠道是否已存在日汇总记录，用于删除渠道前的引用保护。
func (p *SourceDailyStatProvider) ExistsBySourceID(ctx context.Context, sourceID int) (bool, error) {
	return p.client.SourceDailyStat.Query().Where(sourcedailystat.SourceIDEQ(sourceID)).Exist(ctx)
}

// PurgeBeforeBatch 分批删除 stat_date 早于指定截止日期的每日渠道汇总记录，避免单次大事务锁表。
func (p *SourceDailyStatProvider) PurgeBeforeBatch(ctx context.Context, cutoffDate string, batchSize int) (int64, error) {
	if p.sqlDB == nil {
		return 0, fmt.Errorf("product sql db is unavailable")
	}
	if batchSize <= 0 {
		batchSize = 1000
	}
	res, err := p.sqlDB.ExecContext(
		ctx,
		`DELETE FROM source_daily_stats
		 WHERE id IN (
			SELECT id FROM source_daily_stats
			WHERE stat_date < $1::date
			LIMIT $2
		 )`,
		cutoffDate,
		batchSize,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// normalizeDateOnly 将时间截断为 UTC 零点日期值，保证写入 PostgreSQL DATE 列无时区漂移。
func normalizeDateOnly(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)
}
