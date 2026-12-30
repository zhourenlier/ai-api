package repository

import (
	"context"

	productdata "project.com/data/product"
	"project.com/services/admin/model"
)

// ProductSettingRepository 定义管理端按产品 ID 读写产品子库 settings 表的仓储接口。
type ProductSettingRepository interface {
	GetAuth(ctx context.Context, productID int) (model.ProductAuthSetting, error)
	SaveAuth(ctx context.Context, productID int, value model.ProductAuthSetting, updatedBy *int) (model.ProductAuthSetting, error)
}

type productSettingRepository struct {
	manager *productdata.ProductDBManager
}

// NewProductSettingRepository 创建管理端多产品设置仓储实现。
func NewProductSettingRepository(manager *productdata.ProductDBManager) ProductSettingRepository {
	return &productSettingRepository{manager: manager}
}

// GetAuth 按整数 productID 查询对应产品子库的认证开关设置。
func (r *productSettingRepository) GetAuth(ctx context.Context, productID int) (model.ProductAuthSetting, error) {
	db, err := OpenProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.ProductAuthSetting{}, err
	}
	item, err := db.Settings().GetAuth(ctx)
	if err != nil {
		return model.ProductAuthSetting{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
	return item, nil
}

// SaveAuth 按整数 productID 幂等保存对应产品子库的认证开关设置。
func (r *productSettingRepository) SaveAuth(ctx context.Context, productID int, value model.ProductAuthSetting, updatedBy *int) (model.ProductAuthSetting, error) {
	db, err := OpenProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.ProductAuthSetting{}, err
	}
	saved, err := db.Settings().SaveAuth(ctx, value, updatedBy)
	if err != nil {
		return model.ProductAuthSetting{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
	return saved, nil
}
