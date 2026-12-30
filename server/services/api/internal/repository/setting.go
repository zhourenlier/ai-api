package repository

import (
	"context"
	"errors"

	productdata "project.com/data/product"
	sharedmodel "project.com/model"
	"project.com/services/api/model"
)

// SettingRepository 定义用户端按整数产品 ID 读取产品子库 settings 表的仓储接口。
type SettingRepository interface {
	GetAuth(ctx context.Context, productID int) (sharedmodel.AuthSetting, error)
}

type settingRepository struct {
	manager *productdata.ProductDBManager
}

// NewSettingRepository 创建用户端产品配置仓储实现。
func NewSettingRepository(manager *productdata.ProductDBManager) SettingRepository {
	return &settingRepository{manager: manager}
}

// GetAuth 按整数产品 ID 读取目标产品子库的认证与注册开关设置。
func (r *settingRepository) GetAuth(ctx context.Context, productID int) (sharedmodel.AuthSetting, error) {
	db, err := r.manager.Get(ctx, productID)
	if err != nil {
		return sharedmodel.AuthSetting{}, mapProductDBOpenError(err)
	}
	item, err := db.Settings().GetAuth(ctx)
	if err != nil {
		return sharedmodel.AuthSetting{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
	return item, nil
}

// openClientProductDB 经 ProductDBManager 获取复用的产品子库连接池，并映射用户端领域错误。
func openClientProductDB(ctx context.Context, manager *productdata.ProductDBManager, productID int) (*productdata.ProductData, error) {
	db, err := manager.Get(ctx, productID)
	if err != nil {
		return nil, mapProductDBOpenError(err)
	}
	return db, nil
}

// mapProductDBOpenError 统一将 ProductDBManager 返回的连接与路由错误映射为用户端领域错误。
func mapProductDBOpenError(err error) error {
	switch {
	case errors.Is(err, productdata.ErrProductNotFound):
		return model.NewError(model.ErrorNotFound, "PRODUCT_NOT_FOUND", "指定产品不存在")
	case errors.Is(err, productdata.ErrProductNotReady):
		return model.NewError(model.ErrorForbidden, "PRODUCT_UNAVAILABLE", "指定产品尚未就绪或已停用")
	case errors.Is(err, productdata.ErrProductDBUnavailable):
		return model.WrapError(model.ErrorUnavailable, "PRODUCT_DB_UNAVAILABLE", "目标产品数据库暂不可用", err)
	default:
		return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
}
