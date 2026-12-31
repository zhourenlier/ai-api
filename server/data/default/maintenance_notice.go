package data

import (
	"context"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/default/ent"
	"project.com/data/default/ent/maintenancenotice"
	sharedmodel "project.com/model"
)

// MaintenanceNoticeProvider 独占主库 maintenance_notices 表的全部查询与写入操作。
type MaintenanceNoticeProvider struct{ data *Data }

// NewMaintenanceNoticeProvider 创建主库单产品维护通知表的数据访问 Provider。
func NewMaintenanceNoticeProvider(data *Data) *MaintenanceNoticeProvider {
	return &MaintenanceNoticeProvider{data: data}
}

// List 按可选产品 ID 与状态分页查询维护通知，并按开启态优先、更新时间倒序排列。
func (p *MaintenanceNoticeProvider) List(ctx context.Context, productID *int, status *int, offset, limit int) ([]*ent.MaintenanceNotice, int, error) {
	return p.ListByProductIDs(ctx, productID, nil, status, offset, limit)
}

// ListByProductIDs 按可选产品 ID、授权产品集合与状态分页查询维护通知；allowedIDs 为 nil 时不过滤。
func (p *MaintenanceNoticeProvider) ListByProductIDs(ctx context.Context, productID *int, allowedIDs []int, status *int, offset, limit int) ([]*ent.MaintenanceNotice, int, error) {
	if allowedIDs != nil && len(allowedIDs) == 0 {
		return []*ent.MaintenanceNotice{}, 0, nil
	}
	query := p.data.client.MaintenanceNotice.Query()
	if productID != nil && *productID > 0 {
		query = query.Where(maintenancenotice.ProductIDEQ(*productID))
	}
	if allowedIDs != nil {
		query = query.Where(maintenancenotice.ProductIDIn(allowedIDs...))
	}
	if status != nil {
		query = query.Where(maintenancenotice.StatusEQ(*status))
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := query.
		Order(maintenancenotice.ByStatus(sql.OrderDesc()), maintenancenotice.ByUpdatedAt(sql.OrderDesc()), maintenancenotice.ByID(sql.OrderDesc())).
		Offset(offset).
		Limit(limit).
		All(ctx)
	return items, total, err
}

// GetByID 按主键查询单条维护通知。
func (p *MaintenanceNoticeProvider) GetByID(ctx context.Context, id int) (*ent.MaintenanceNotice, error) {
	return p.data.client.MaintenanceNotice.Get(ctx, id)
}

// GetEnabledByProductID 查询指定产品当前唯一开启中的维护通知，供前端 API 拦截中间件使用。
func (p *MaintenanceNoticeProvider) GetEnabledByProductID(ctx context.Context, productID int) (*ent.MaintenanceNotice, error) {
	return p.data.client.MaintenanceNotice.Query().
		Where(maintenancenotice.ProductIDEQ(productID), maintenancenotice.StatusEQ(sharedmodel.MaintenanceStatusEnabled)).
		Order(maintenancenotice.ByID(sql.OrderDesc())).
		First(ctx)
}

// HasOtherEnabled 检查同一产品下是否存在除 excludeID 外已开启的维护通知，用于保障单产品唯一开启约束。
func (p *MaintenanceNoticeProvider) HasOtherEnabled(ctx context.Context, productID, excludeID int) (bool, error) {
	query := p.data.client.MaintenanceNotice.Query().
		Where(maintenancenotice.ProductIDEQ(productID), maintenancenotice.StatusEQ(sharedmodel.MaintenanceStatusEnabled))
	if excludeID > 0 {
		query = query.Where(maintenancenotice.IDNEQ(excludeID))
	}
	return query.Exist(ctx)
}

// MaintenanceNoticeWriteInput 描述创建或更新单产品维护通知的写入字段。
type MaintenanceNoticeWriteInput struct {
	ProductID int
	Title     string
	Content   string
	Status    int
	StartAt   *time.Time
	EndAt     *time.Time
	UpdatedBy *int
}

// Create 新增单产品维护通知记录。
func (p *MaintenanceNoticeProvider) Create(ctx context.Context, input MaintenanceNoticeWriteInput) (*ent.MaintenanceNotice, error) {
	builder := p.data.client.MaintenanceNotice.Create().
		SetProductID(input.ProductID).
		SetTitle(input.Title).
		SetContent(input.Content).
		SetStatus(input.Status)
	if input.StartAt != nil {
		builder.SetStartAt(*input.StartAt)
	}
	if input.EndAt != nil {
		builder.SetEndAt(*input.EndAt)
	}
	if input.UpdatedBy != nil {
		builder.SetUpdatedBy(*input.UpdatedBy)
	}
	return builder.Save(ctx)
}

// Update 更新维护通知文案、维护时段与开关状态，严禁变更所属 product_id。
func (p *MaintenanceNoticeProvider) Update(ctx context.Context, id int, input MaintenanceNoticeWriteInput) (*ent.MaintenanceNotice, error) {
	builder := p.data.client.MaintenanceNotice.UpdateOneID(id).
		SetTitle(input.Title).
		SetContent(input.Content).
		SetStatus(input.Status)
	if input.StartAt != nil {
		builder.SetStartAt(*input.StartAt)
	} else {
		builder.ClearStartAt()
	}
	if input.EndAt != nil {
		builder.SetEndAt(*input.EndAt)
	} else {
		builder.ClearEndAt()
	}
	if input.UpdatedBy != nil {
		builder.SetUpdatedBy(*input.UpdatedBy)
	}
	return builder.Save(ctx)
}

// Delete 删除已关闭的维护通知记录。
func (p *MaintenanceNoticeProvider) Delete(ctx context.Context, id int) error {
	return p.data.client.MaintenanceNotice.DeleteOneID(id).Exec(ctx)
}
