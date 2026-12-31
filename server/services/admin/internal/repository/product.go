package repository

import (
	"context"
	"time"

	"project.com/conf"
	data "project.com/data/default"
	"project.com/data/default/ent"
	"project.com/services/admin/model"
)

// ProductRepository 定义管理端产品元数据的持久化访问接口。
type ProductRepository interface {
	List(ctx context.Context, status *int, allowedIDs []int, page model.Page) ([]model.Product, int, error)
	ListReady(ctx context.Context, allowedIDs []int) ([]model.ProductOption, error)
	GetByID(ctx context.Context, id int) (model.Product, error)
	Create(ctx context.Context, productKey, name, description, dbName, queueMode string) (model.Product, error)
	UpdateMeta(ctx context.Context, id int, name, description string, status int) (model.Product, error)
	MarkRequested(ctx context.Context, id int, now time.Time) (model.Product, error)
}

type productRepository struct {
	products *data.ProductProvider
	cfg      *conf.Configs
}

// NewProductRepository 创建主库产品仓储，同时支持按配置计算 dbSource（default/override）。
func NewProductRepository(products *data.ProductProvider, cfg *conf.Configs) ProductRepository {
	return &productRepository{products: products, cfg: cfg}
}

// List 按状态及可选授权产品集合分页查询主库产品列表。
func (r *productRepository) List(ctx context.Context, status *int, allowedIDs []int, page model.Page) ([]model.Product, int, error) {
	items, total, err := r.products.ListByIDs(ctx, status, allowedIDs, page.Offset(), page.PageSize)
	if err != nil {
		return nil, 0, mapInternalError(err)
	}
	result := make([]model.Product, 0, len(items))
	for _, item := range items {
		result = append(result, r.toModel(item))
	}
	return result, total, nil
}

// ListReady 按可选授权产品集合返回已就绪产品选项，供后台产品切换器下拉使用。
func (r *productRepository) ListReady(ctx context.Context, allowedIDs []int) ([]model.ProductOption, error) {
	items, err := r.products.ListReadyByIDs(ctx, allowedIDs)
	if err != nil {
		return nil, mapInternalError(err)
	}
	result := make([]model.ProductOption, 0, len(items))
	for _, item := range items {
		result = append(result, model.ProductOption{ID: item.ID, ProductKey: item.ProductKey, Name: item.Name})
	}
	return result, nil
}

// GetByID 按主键查询单个产品详情。
func (r *productRepository) GetByID(ctx context.Context, id int) (model.Product, error) {
	item, err := r.products.GetByID(ctx, id)
	if err != nil {
		if ent.IsNotFound(err) {
			return model.Product{}, model.NewError(model.ErrorNotFound, "PRODUCT_NOT_FOUND", "指定产品不存在")
		}
		return model.Product{}, mapInternalError(err)
	}
	return r.toModel(item), nil
}

// Create 在主库写入新产品记录，唯一键冲突时统一映射为 PRODUCT_ALREADY_EXISTS。
func (r *productRepository) Create(ctx context.Context, productKey, name, description, dbName, queueMode string) (model.Product, error) {
	item, err := r.products.Create(ctx, productKey, name, description, dbName, queueMode)
	if err != nil {
		if ent.IsConstraintError(err) {
			return model.Product{}, model.NewError(model.ErrorConflict, "PRODUCT_ALREADY_EXISTS", "产品标识或数据库名已存在")
		}
		return model.Product{}, mapInternalError(err)
	}
	return r.toModel(item), nil
}

// UpdateMeta 更新产品展示信息与启停状态。
func (r *productRepository) UpdateMeta(ctx context.Context, id int, name, description string, status int) (model.Product, error) {
	item, err := r.products.UpdateMeta(ctx, id, name, description, status)
	if err != nil {
		if ent.IsNotFound(err) {
			return model.Product{}, model.NewError(model.ErrorNotFound, "PRODUCT_NOT_FOUND", "指定产品不存在")
		}
		return model.Product{}, mapInternalError(err)
	}
	return r.toModel(item), nil
}

// MarkRequested 重置失败或超时的产品为 pending 并刷新最近投递时间。
func (r *productRepository) MarkRequested(ctx context.Context, id int, now time.Time) (model.Product, error) {
	item, err := r.products.MarkRequested(ctx, id, now)
	if err != nil {
		if ent.IsNotFound(err) {
			return model.Product{}, model.NewError(model.ErrorNotFound, "PRODUCT_NOT_FOUND", "指定产品不存在")
		}
		return model.Product{}, mapInternalError(err)
	}
	return r.toModel(item), nil
}

// toModel 将主库 Ent Product 映射为领域模型，并依据 overrides 配置计算 dbSource（不暴露任何地址或密码）。
func (r *productRepository) toModel(item *ent.Product) model.Product {
	source := conf.ProductDBSourceDefault
	if r.cfg != nil {
		_, source = r.cfg.Data.Product.ResolveProductDB(item.ProductKey)
	}
	return model.Product{
		ID:                item.ID,
		ProductKey:        item.ProductKey,
		Name:              item.Name,
		Description:       item.Description,
		DBName:            item.DbName,
		DBSource:          source,
		QueueMode:         item.QueueMode,
		Status:            item.Status,
		SchemaVersion:     item.SchemaVersion,
		ProvisionAttempts: item.ProvisionAttempts,
		LastError:         item.LastError,
		LastRequestedAt:   item.LastRequestedAt,
		LastMigratedAt:    item.LastMigratedAt,
		CreatedAt:         item.CreatedAt,
		UpdatedAt:         item.UpdatedAt,
	}
}
