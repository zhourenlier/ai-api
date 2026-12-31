package data

import (
	"context"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/default/ent"
	"project.com/data/default/ent/product"
	sharedmodel "project.com/model"
)

// ProductProvider 独占主库 products 表的全部查询与状态更新操作。
type ProductProvider struct{ data *Data }

// NewProductProvider 创建主库产品表数据访问 Provider。
func NewProductProvider(data *Data) *ProductProvider {
	return &ProductProvider{data: data}
}

// Create 在主库写入新产品记录，初始状态固定为 pending 并记录建库请求时间。
func (p *ProductProvider) Create(ctx context.Context, productKey, name, description, dbName, queueMode string) (*ent.Product, error) {
	now := time.Now()
	if queueMode == "" {
		queueMode = sharedmodel.ProductQueueModeShared
	}
	return p.data.client.Product.Create().
		SetProductKey(productKey).
		SetName(name).
		SetDescription(description).
		SetDbName(dbName).
		SetQueueMode(queueMode).
		SetStatus(sharedmodel.ProductStatusPending).
		SetLastRequestedAt(now).
		Save(ctx)
}

// GetByID 按整数主键查询产品元数据。
func (p *ProductProvider) GetByID(ctx context.Context, id int) (*ent.Product, error) {
	return p.data.client.Product.Get(ctx, id)
}

// GetByKey 按唯一产品标识查询产品元数据，供外部请求头解析使用。
func (p *ProductProvider) GetByKey(ctx context.Context, productKey string) (*ent.Product, error) {
	return p.data.client.Product.Query().Where(product.ProductKeyEQ(productKey)).Only(ctx)
}

// List 按可选状态分页查询主库产品列表。
func (p *ProductProvider) List(ctx context.Context, status *int, offset, limit int) ([]*ent.Product, int, error) {
	return p.ListByIDs(ctx, status, nil, offset, limit)
}

// ListByIDs 按可选状态与授权产品 ID 集合分页查询主库产品列表；allowedIDs 为 nil 时不过滤。
func (p *ProductProvider) ListByIDs(ctx context.Context, status *int, allowedIDs []int, offset, limit int) ([]*ent.Product, int, error) {
	if allowedIDs != nil && len(allowedIDs) == 0 {
		return []*ent.Product{}, 0, nil
	}
	query := p.data.client.Product.Query()
	if status != nil {
		query = query.Where(product.StatusEQ(*status))
	}
	if allowedIDs != nil {
		query = query.Where(product.IDIn(allowedIDs...))
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := query.Order(product.ByID(sql.OrderDesc())).Offset(offset).Limit(limit).All(ctx)
	return items, total, err
}

// FindByIDs 批量按主键查询产品，用于管理员组绑定指定产品范围时的合法性校验。
func (p *ProductProvider) FindByIDs(ctx context.Context, ids []int) ([]*ent.Product, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return p.data.client.Product.Query().Where(product.IDIn(ids...)).All(ctx)
}

// ListReady 返回全部已就绪产品列表，供后台切换器与启动自检使用。
func (p *ProductProvider) ListReady(ctx context.Context) ([]*ent.Product, error) {
	return p.ListReadyByIDs(ctx, nil)
}

// ListReadyByIDs 按可选授权产品 ID 集合返回已就绪产品列表；allowedIDs 为 nil 时返回全部。
func (p *ProductProvider) ListReadyByIDs(ctx context.Context, allowedIDs []int) ([]*ent.Product, error) {
	if allowedIDs != nil && len(allowedIDs) == 0 {
		return []*ent.Product{}, nil
	}
	query := p.data.client.Product.Query().Where(product.StatusEQ(sharedmodel.ProductStatusReady))
	if allowedIDs != nil {
		query = query.Where(product.IDIn(allowedIDs...))
	}
	return query.Order(product.ByID(sql.OrderAsc())).All(ctx)
}

// ListMigrated 返回全部曾经建库成功（last_migrated_at 非空）的产品列表，供批量迁移与启动自检使用。
func (p *ProductProvider) ListMigrated(ctx context.Context) ([]*ent.Product, error) {
	return p.data.client.Product.Query().
		Where(product.LastMigratedAtNotNil()).
		Order(product.ByID(sql.OrderAsc())).
		All(ctx)
}

// UpdateMeta 更新产品展示名称、描述与启停状态，严禁修改不可变的 product_key 与 db_name。
func (p *ProductProvider) UpdateMeta(ctx context.Context, id int, name, description string, status int) (*ent.Product, error) {
	return p.data.client.Product.UpdateOneID(id).
		SetName(name).
		SetDescription(description).
		SetStatus(status).
		Save(ctx)
}

// MarkRequested 刷新最近建库投递时间并将失败产品重置为 pending，供手动重新建库使用。
func (p *ProductProvider) MarkRequested(ctx context.Context, id int, now time.Time) (*ent.Product, error) {
	return p.data.client.Product.UpdateOneID(id).
		SetStatus(sharedmodel.ProductStatusPending).
		SetLastError("").
		SetLastRequestedAt(now).
		Save(ctx)
}

// MarkProvisioning 仅在产品处于 pending 或 failed 时原子切换为 provisioning 并递增尝试次数。
func (p *ProductProvider) MarkProvisioning(ctx context.Context, id int) (bool, error) {
	affected, err := p.data.client.Product.Update().
		Where(product.IDEQ(id), product.StatusIn(sharedmodel.ProductStatusPending, sharedmodel.ProductStatusFailed)).
		SetStatus(sharedmodel.ProductStatusProvisioning).
		AddProvisionAttempts(1).
		Save(ctx)
	return affected > 0, err
}

// MarkReady 在建库与公共表迁移成功后回写就绪状态、Schema 版本与迁移时间。
func (p *ProductProvider) MarkReady(ctx context.Context, id int, schemaVersion string, migratedAt time.Time) error {
	_, err := p.data.client.Product.UpdateOneID(id).
		SetStatus(sharedmodel.ProductStatusReady).
		SetSchemaVersion(schemaVersion).
		SetLastError("").
		SetLastMigratedAt(migratedAt).
		Save(ctx)
	return err
}

// MarkFailed 在建库或迁移失败时记录失败状态与脱敏错误原因。
func (p *ProductProvider) MarkFailed(ctx context.Context, id int, lastError string) error {
	if len(lastError) > 500 {
		lastError = lastError[:500]
	}
	_, err := p.data.client.Product.UpdateOneID(id).
		SetStatus(sharedmodel.ProductStatusFailed).
		SetLastError(lastError).
		Save(ctx)
	return err
}
