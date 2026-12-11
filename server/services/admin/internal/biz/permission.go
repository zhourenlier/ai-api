package biz

import (
	"context"

	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

var PermissionCatalog = []PermissionInput{{Code: "system.admin.read", Name: "查看管理员", Module: "系统管理"}, {Code: "system.admin.create", Name: "创建管理员", Module: "系统管理"}, {Code: "system.admin.update", Name: "编辑管理员", Module: "系统管理"}, {Code: "system.admin.delete", Name: "删除管理员", Module: "系统管理"}, {Code: "system.admin-group.read", Name: "查看管理员组", Module: "系统管理"}, {Code: "system.admin-group.create", Name: "创建管理员组", Module: "系统管理"}, {Code: "system.admin-group.update", Name: "编辑管理员组", Module: "系统管理"}, {Code: "system.admin-group.delete", Name: "删除管理员组", Module: "系统管理"}, {Code: "system.permission.read", Name: "查看权限目录", Module: "系统管理"}, {Code: "system.audit-log.read", Name: "查看审计日志", Module: "系统管理"}}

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
