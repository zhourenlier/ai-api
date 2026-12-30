package repository

import (
	"context"
	"errors"

	"project.com/data/default/ent"
	"project.com/data/default/operate"
	productdata "project.com/data/product"
	"project.com/services/admin/model"
)

// OpenProductDB 经 ProductDBManager 获取复用的产品子库连接池，并映射管理端统一领域错误。
func OpenProductDB(ctx context.Context, manager *productdata.ProductDBManager, productID int) (*productdata.ProductData, error) {
	db, err := manager.Get(ctx, productID)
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

// mapReadError 将持久化未找到错误转换为领域未找到错误。
func mapReadError(err error) error {
	if ent.IsNotFound(err) {
		return model.WrapError(model.ErrorNotFound, "NOT_FOUND", "资源不存在", err)
	}
	return mapInternalError(err)
}

// mapWriteError 将持久化未找到、约束冲突和内部错误统一分类。
func mapWriteError(err error, conflictCode, conflictMessage string) error {
	if ent.IsNotFound(err) {
		return model.WrapError(model.ErrorNotFound, "NOT_FOUND", "资源不存在", err)
	}
	if ent.IsConstraintError(err) {
		return model.WrapError(model.ErrorConflict, conflictCode, conflictMessage, err)
	}
	return mapInternalError(err)
}

// mapMutationError 为无返回值写操作提供通用错误映射。
func mapMutationError(err error) error {
	if err == nil {
		return nil
	}
	return mapWriteError(err, "CONFLICT", "资源状态冲突")
}

// mapInternalError 保留已有领域错误，否则隐藏底层错误细节。
func mapInternalError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := model.AsError(err); ok {
		return err
	}
	return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
}

// mapGroupWriteError 将权限缺失和唯一冲突转换为稳定领域错误。
func mapGroupWriteError(err error) error {
	if errors.Is(err, operate.ErrPermissionCodesMissing) {
		return model.WrapError(model.ErrorInvalid, "INVALID_PERMISSION", "包含未同步的权限", err)
	}
	return mapWriteError(err, "ADMIN_GROUP_EXISTS", "管理员组名称已存在")
}

// mapBootstrapWriteError 将初始化重复或约束冲突映射为既有稳定错误。
func mapBootstrapWriteError(err error) error {
	if errors.Is(err, operate.ErrAdminExists) {
		return model.WrapError(model.ErrorConflict, "ADMIN_EXISTS", "root 管理员已存在", err)
	}
	return mapWriteError(err, "ADMIN_EXISTS", "root 管理员已存在")
}
