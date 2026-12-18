package biz

import (
	"context"

	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

// PermissionCatalog 复用领域模型层唯一权限目录，避免业务用例与种子迁移脚本漂移。
var PermissionCatalog = model.PermissionCatalog

type PermissionUsecase struct {
	permissions repository.PermissionRepository
}

// NewPermissionUsecase 创建权限目录业务用例。
func NewPermissionUsecase(permissions repository.PermissionRepository) *PermissionUsecase {
	return &PermissionUsecase{permissions: permissions}
}

// List 返回已发布的权限目录。
func (u *PermissionUsecase) List(ctx context.Context) ([]model.Permission, error) {
	return u.permissions.List(ctx)
}

// SyncCatalog 将代码声明的权限目录同步到数据层。
func (u *PermissionUsecase) SyncCatalog(ctx context.Context) error {
	return u.permissions.Upsert(ctx, PermissionCatalog)
}
