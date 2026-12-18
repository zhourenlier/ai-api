package bridge

import (
	"context"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
)

// ProductMetaAdapter 将主库 ProductProvider 适配为 data/product.ProductMetaLookup 窄接口。
type ProductMetaAdapter struct {
	products *defaultdata.ProductProvider
}

// NewProductMetaAdapter 创建跨服务共享的产品元数据查询适配器。
func NewProductMetaAdapter(products *defaultdata.ProductProvider) *ProductMetaAdapter {
	return &ProductMetaAdapter{products: products}
}

// LookupProductByID 按整数 productID 查询主库产品元数据，供 ProductDBManager 连接池复用使用。
func (a *ProductMetaAdapter) LookupProductByID(ctx context.Context, productID int) (productdata.ProductMeta, error) {
	item, err := a.products.GetByID(ctx, productID)
	if err != nil {
		if defaultdata.IsNotFound(err) {
			return productdata.ProductMeta{}, productdata.ErrProductNotFound
		}
		return productdata.ProductMeta{}, err
	}
	return productdata.ProductMeta{
		ID:         item.ID,
		ProductKey: item.ProductKey,
		DBName:     item.DbName,
		Status:     item.Status,
	}, nil
}
