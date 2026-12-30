package worker

import (
	"context"
	"errors"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	sharedmodel "project.com/model"
	"project.com/services/worker/consumer/handlers"
)

// readyProductTarget 封装已就绪产品的元信息与复用数据库连接，避免跨包暴露 Ent 实体。
type readyProductTarget struct {
	ProductKey string
	QueueMode  string
	DB         *productdata.ProductData
}

// resolveReadyProductTarget 校验主库产品处于 ready 状态并返回基础元信息及产品子库连接。
func resolveReadyProductTarget(ctx context.Context, products *defaultdata.ProductProvider, manager *productdata.ProductDBManager, productID int) (readyProductTarget, error) {
	item, err := products.GetByID(ctx, productID)
	if err != nil {
		if defaultdata.IsNotFound(err) {
			return readyProductTarget{}, handlers.ErrProductTargetNotFound
		}
		return readyProductTarget{}, err
	}
	if item.Status == sharedmodel.ProductStatusDisabled {
		return readyProductTarget{}, handlers.ErrProductTargetDisabled
	}
	if item.Status != sharedmodel.ProductStatusReady {
		return readyProductTarget{}, handlers.ErrProductTargetNotReady
	}
	db, err := manager.Get(ctx, productID)
	if err != nil {
		if errors.Is(err, productdata.ErrProductDBUnavailable) {
			return readyProductTarget{}, handlers.ErrProductTargetDBUnavailable
		}
		if errors.Is(err, productdata.ErrProductNotReady) {
			return readyProductTarget{}, handlers.ErrProductTargetNotReady
		}
		return readyProductTarget{}, err
	}
	return readyProductTarget{
		ProductKey: item.ProductKey,
		QueueMode:  item.QueueMode,
		DB:         db,
	}, nil
}

// resolveReadyProductDB 校验主库产品处于 ready 状态并从连接池管理器获取复用连接。
func resolveReadyProductDB(ctx context.Context, products *defaultdata.ProductProvider, manager *productdata.ProductDBManager, productID int) (*productdata.ProductData, error) {
	target, err := resolveReadyProductTarget(ctx, products, manager, productID)
	if err != nil {
		return nil, err
	}
	return target.DB, nil
}
