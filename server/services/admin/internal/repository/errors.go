package repository

import (
	"errors"
	"project.com/data/default/ent"
	"project.com/data/default/operate"
	"project.com/services/admin/model"
)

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
