package repository

import (
	"context"

	data "project.com/data/default"
	"project.com/services/admin/model"
)

type PermissionRepository interface {
	List(context.Context) ([]model.Permission, error)
	Upsert(context.Context, []model.PermissionInput) error
}

type permissionRepository struct{ permissions *data.PermissionProvider }

// NewPermissionRepository 创建权限目录的持久化无关仓储。
func NewPermissionRepository(permissions *data.PermissionProvider) PermissionRepository {
	return &permissionRepository{permissions: permissions}
}

// List 查询已发布权限目录。
func (r *permissionRepository) List(ctx context.Context) ([]model.Permission, error) {
	items, err := r.permissions.List(ctx)
	if err != nil {
		return nil, mapInternalError(err)
	}
	result := make([]model.Permission, 0, len(items))
	for _, item := range items {
		result = append(result, permissionModel(item))
	}
	return result, nil
}

// Upsert 同步代码声明的权限目录。
func (r *permissionRepository) Upsert(ctx context.Context, values []model.PermissionInput) error {
	return mapInternalError(r.permissions.Upsert(ctx, permissionDataInputs(values)))
}
