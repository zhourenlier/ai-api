package worker

import (
	"context"
	"errors"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	sharedmodel "project.com/model"
	"project.com/services/worker/consumer/handlers"
)

// resolveReadyProductDB 校验主库产品处于 ready 状态并从连接池管理器获取复用连接。
func resolveReadyProductDB(ctx context.Context, products *defaultdata.ProductProvider, manager *productdata.ProductDBManager, productID int) (*productdata.ProductData, error) {
	item, err := products.GetByID(ctx, productID)
	if err != nil {
		if defaultdata.IsNotFound(err) {
			return nil, handlers.ErrProductTargetNotFound
		}
		return nil, err
	}
	if item.Status == sharedmodel.ProductStatusDisabled {
		return nil, handlers.ErrProductTargetDisabled
	}
	if item.Status != sharedmodel.ProductStatusReady {
		return nil, handlers.ErrProductTargetNotReady
	}
	db, err := manager.Get(ctx, productID)
	if err != nil {
		if errors.Is(err, productdata.ErrProductDBUnavailable) {
			return nil, handlers.ErrProductTargetDBUnavailable
		}
		if errors.Is(err, productdata.ErrProductNotReady) {
			return nil, handlers.ErrProductTargetNotReady
		}
		return nil, err
	}
	return db, nil
}
