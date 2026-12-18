package repository

import (
	"context"
	"errors"

	productdata "project.com/data/product"
	"project.com/services/admin/model"
)

// SourceRepository 定义管理端按整数产品 ID 访问对应产品子库渠道、日汇总与事件日志表的仓储接口。
type SourceRepository interface {
	ListSources(ctx context.Context, productID int, keyword string, page model.Page) ([]model.Source, int, error)
	GetSourceByID(ctx context.Context, productID, sourceID int) (model.Source, error)
	CreateSource(ctx context.Context, productID int, name string) (model.Source, error)
	DeleteSource(ctx context.Context, productID, sourceID int) error
	HasSourceReferences(ctx context.Context, productID, sourceID int) (bool, error)
	ListDailyStats(ctx context.Context, productID int, filter model.SourceDailyStatFilter) ([]model.SourceDailyStat, error)
	ListEventLogs(ctx context.Context, productID int, filter model.SourceEventLogFilter) (model.SourceEventLogCursorPage, error)
}

type sourceRepository struct {
	manager *productdata.ProductDBManager
}

// NewSourceRepository 创建经 ProductDBManager 路由的多产品渠道与事件统计仓储。
func NewSourceRepository(manager *productdata.ProductDBManager) SourceRepository {
	return &sourceRepository{manager: manager}
}

// ListSources 分页查询指定产品子库中的推广渠道列表（纯只读查询，默认渠道由建库阶段初始化）。
func (r *sourceRepository) ListSources(ctx context.Context, productID int, keyword string, page model.Page) ([]model.Source, int, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return nil, 0, err
	}
	items, total, err := db.Sources().List(ctx, keyword, page.Offset(), page.PageSize)
	if err != nil {
		return nil, 0, mapSourceError(err)
	}
	result := make([]model.Source, 0, len(items))
	for _, item := range items {
		result = append(result, model.Source{ID: item.ID, Name: item.Name, CreatedAt: item.CreatedAt})
	}
	return result, total, nil
}

// GetSourceByID 按主键查询指定产品子库中的推广渠道。
func (r *sourceRepository) GetSourceByID(ctx context.Context, productID, sourceID int) (model.Source, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.Source{}, err
	}
	item, err := db.Sources().GetByID(ctx, sourceID)
	if err != nil {
		return model.Source{}, mapSourceError(err)
	}
	return model.Source{ID: item.ID, Name: item.Name, CreatedAt: item.CreatedAt}, nil
}

// CreateSource 在指定产品子库中新增推广渠道记录。
func (r *sourceRepository) CreateSource(ctx context.Context, productID int, name string) (model.Source, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.Source{}, err
	}
	item, err := db.Sources().Create(ctx, name)
	if err != nil {
		return model.Source{}, mapSourceError(err)
	}
	return model.Source{ID: item.ID, Name: item.Name, CreatedAt: item.CreatedAt}, nil
}

// DeleteSource 按主键删除指定产品子库中的推广渠道记录。
func (r *sourceRepository) DeleteSource(ctx context.Context, productID, sourceID int) error {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return err
	}
	if err := db.Sources().Delete(ctx, sourceID); err != nil {
		return mapSourceError(err)
	}
	return nil
}

// HasSourceReferences 检查指定渠道在当前产品子库中是否已存在日汇总或设备事件明细记录。
func (r *sourceRepository) HasSourceReferences(ctx context.Context, productID, sourceID int) (bool, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return false, err
	}
	hasStats, err := db.SourceDailyStats().ExistsBySourceID(ctx, sourceID)
	if err != nil {
		return false, mapSourceError(err)
	}
	if hasStats {
		return true, nil
	}
	hasLogs, err := db.SourceEventLogs().ExistsBySourceID(ctx, sourceID)
	if err != nil {
		return false, mapSourceError(err)
	}
	return hasLogs, nil
}

// ListDailyStats 按筛选条件查询当前产品子库的每日渠道事件汇总并批量补全渠道名称。
func (r *sourceRepository) ListDailyStats(ctx context.Context, productID int, filter model.SourceDailyStatFilter) ([]model.SourceDailyStat, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return nil, err
	}
	rows, err := db.SourceDailyStats().List(ctx, productdata.SourceDailyStatFilter{
		StartDate: filter.StartDate,
		EndDate:   filter.EndDate,
		SourceID:  filter.SourceID,
		EventType: filter.EventType,
	})
	if err != nil {
		return nil, mapSourceError(err)
	}
	sourceIDs := collectStatSourceIDs(rows)
	names, err := db.Sources().ListByIDs(ctx, sourceIDs)
	if err != nil {
		return nil, mapSourceError(err)
	}
	result := make([]model.SourceDailyStat, 0, len(rows))
	for _, row := range rows {
		result = append(result, model.SourceDailyStat{
			StatDate:          row.StatDate.Format("2006-01-02"),
			SourceID:          row.SourceID,
			SourceName:        names[row.SourceID],
			EventType:         row.EventType,
			TotalCount:        row.TotalCount,
			UniqueDeviceCount: row.UniqueDeviceCount,
			UpdatedAt:         row.UpdatedAt,
		})
	}
	return result, nil
}

// ListEventLogs 按设备码、渠道、事件类型、操作系统平台与时间区间执行游标分页查询并补全渠道名称。
func (r *sourceRepository) ListEventLogs(ctx context.Context, productID int, filter model.SourceEventLogFilter) (model.SourceEventLogCursorPage, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.SourceEventLogCursorPage{}, err
	}
	rows, nextCursor, hasMore, err := db.SourceEventLogs().ListCursor(ctx, productdata.SourceEventLogFilter{
		DeviceCode: filter.DeviceCode,
		SourceID:   filter.SourceID,
		EventType:  filter.EventType,
		Os:         filter.Os,
		StartAt:    filter.StartAt,
		EndAt:      filter.EndAt,
		Cursor:     filter.Cursor,
		Limit:      filter.Limit,
	})
	if err != nil {
		return model.SourceEventLogCursorPage{}, mapSourceError(err)
	}
	sourceIDs := collectLogSourceIDs(rows)
	names, err := db.Sources().ListByIDs(ctx, sourceIDs)
	if err != nil {
		return model.SourceEventLogCursorPage{}, mapSourceError(err)
	}
	result := make([]model.SourceEventLog, 0, len(rows))
	for _, row := range rows {
		result = append(result, model.SourceEventLog{
			ID:         row.ID,
			SourceID:   row.SourceID,
			SourceName: names[row.SourceID],
			EventType:  row.EventType,
			Os:         row.Os,
			DeviceCode: row.DeviceCode,
			CreatedAt:  row.CreatedAt,
			UpdatedAt:  row.UpdatedAt,
		})
	}
	return model.SourceEventLogCursorPage{
		Items:      result,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// openProductDB 经 ProductDBManager 获取复用连接池并将连接状态错误映射为稳定领域错误。
func (r *sourceRepository) openProductDB(ctx context.Context, productID int) (*productdata.ProductData, error) {
	db, err := r.manager.Get(ctx, productID)
	if err == nil {
		return db, nil
	}
	switch {
	case errors.Is(err, productdata.ErrProductNotFound):
		return nil, model.NewError(model.ErrorNotFound, "PRODUCT_NOT_FOUND", "指定产品不存在")
	case errors.Is(err, productdata.ErrProductNotReady):
		return nil, model.NewError(model.ErrorForbidden, "PRODUCT_UNAVAILABLE", "指定产品尚未就绪或已停用")
	case errors.Is(err, productdata.ErrProductDBUnavailable):
		return nil, model.WrapError(model.ErrorUnavailable, "PRODUCT_DB_UNAVAILABLE", "目标产品数据库暂不可用", err)
	default:
		return nil, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
}
