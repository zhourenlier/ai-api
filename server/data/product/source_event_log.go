package product

import (
	"context"
	stdsql "database/sql"
	"fmt"
	"strings"
	"time"

	"project.com/data/product/ent"
	"project.com/data/product/ent/sourceeventlog"
)

// SourceEventLogCreateInput 描述写入单条设备事件明细日志所需的字段。
type SourceEventLogCreateInput struct {
	SourceID   int
	EventType  int
	Os         int
	DeviceCode string
	CreatedAt  time.Time
}

// SourceEventLogFilter 描述按游标分页查询单条设备事件明细日志的筛选条件。
type SourceEventLogFilter struct {
	DeviceCode string
	SourceID   int
	EventType  int
	Os         *int
	StartAt    *time.Time
	EndAt      *time.Time
	Cursor     int
	Limit      int
}

// SourceEventLogProvider 封装单个产品子库 source_event_logs 表的写入、当日设备判重、游标分页查询与分批清理能力。
type SourceEventLogProvider struct {
	client *ent.Client
	sqlDB  *stdsql.DB
}

// Create 在当前产品子库写入一条单设备事件明细日志（含操作系统平台枚举 os）。
func (p *SourceEventLogProvider) Create(ctx context.Context, input SourceEventLogCreateInput) (*ent.SourceEventLog, error) {
	createdAt := input.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now()
	}
	return p.client.SourceEventLog.Create().
		SetSourceID(input.SourceID).
		SetEventType(input.EventType).
		SetOs(input.Os).
		SetDeviceCode(input.DeviceCode).
		SetCreatedAt(createdAt).
		SetUpdatedAt(createdAt).
		Save(ctx)
}

// ExistsInRange 判断指定渠道、事件类型与设备码在时间区间内是否已存在记录，用于计算当日去重设备数 UV。
func (p *SourceEventLogProvider) ExistsInRange(ctx context.Context, sourceID, eventType int, deviceCode string, dayStart, dayEnd time.Time) (bool, error) {
	return p.client.SourceEventLog.Query().
		Where(
			sourceeventlog.SourceIDEQ(sourceID),
			sourceeventlog.EventTypeEQ(eventType),
			sourceeventlog.DeviceCodeEQ(deviceCode),
			sourceeventlog.CreatedAtGTE(dayStart),
			sourceeventlog.CreatedAtLT(dayEnd),
		).
		Exist(ctx)
}

// ExistsBySourceID 判断指定渠道是否已有关联事件明细日志，用于删除渠道前的引用保护。
func (p *SourceEventLogProvider) ExistsBySourceID(ctx context.Context, sourceID int) (bool, error) {
	return p.client.SourceEventLog.Query().Where(sourceeventlog.SourceIDEQ(sourceID)).Exist(ctx)
}

// ListCursor 按设备码、渠道、事件类型、操作系统平台与时间区间执行无 COUNT 游标倒序分页查询。
func (p *SourceEventLogProvider) ListCursor(ctx context.Context, filter SourceEventLogFilter) ([]*ent.SourceEventLog, int, bool, error) {
	query := p.client.SourceEventLog.Query()
	if code := strings.TrimSpace(filter.DeviceCode); code != "" {
		query = query.Where(sourceeventlog.DeviceCodeEQ(code))
	}
	if filter.SourceID > 0 {
		query = query.Where(sourceeventlog.SourceIDEQ(filter.SourceID))
	}
	if filter.EventType > 0 {
		query = query.Where(sourceeventlog.EventTypeEQ(filter.EventType))
	}
	if filter.Os != nil {
		query = query.Where(sourceeventlog.OsEQ(*filter.Os))
	}
	if filter.StartAt != nil {
		query = query.Where(sourceeventlog.CreatedAtGTE(*filter.StartAt))
	}
	if filter.EndAt != nil {
		query = query.Where(sourceeventlog.CreatedAtLTE(*filter.EndAt))
	}
	if filter.Cursor > 0 {
		query = query.Where(sourceeventlog.IDLT(filter.Cursor))
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	rows, err := query.Order(ent.Desc(sourceeventlog.FieldID)).Limit(limit + 1).All(ctx)
	if err != nil {
		return nil, 0, false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	var nextCursor int
	if hasMore && len(rows) > 0 {
		nextCursor = rows[len(rows)-1].ID
	}
	return rows, nextCursor, hasMore, nil
}

// PurgeBeforeBatch 配合 created_at BRIN 索引分批删除早于截止时间的设备事件明细日志，避免末批全表扫描。
func (p *SourceEventLogProvider) PurgeBeforeBatch(ctx context.Context, before time.Time, batchSize int) (int64, error) {
	if p.sqlDB == nil {
		return 0, fmt.Errorf("product sql db is unavailable")
	}
	if batchSize <= 0 {
		batchSize = 1000
	}
	res, err := p.sqlDB.ExecContext(
		ctx,
		`DELETE FROM source_event_logs
		 WHERE id IN (
			SELECT id FROM source_event_logs
			WHERE created_at < $1
			LIMIT $2
		 )`,
		before,
		batchSize,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
