package repository

import (
	"context"

	"project.com/data/default/operate"
	"project.com/services/admin/model"
)

type BootstrapRepository interface {
	BootstrapRoot(context.Context, model.AdminInput, []model.PermissionInput) error
}

type bootstrapRepository struct{ operate *operate.AdminOperateProvider }

// NewBootstrapRepository 创建受控 root 原子初始化仓储。
func NewBootstrapRepository(operateProvider *operate.AdminOperateProvider) BootstrapRepository {
	return &bootstrapRepository{operate: operateProvider}
}

// BootstrapRoot 在单一事务内同步权限、root 组和 root 管理员。
func (r *bootstrapRepository) BootstrapRoot(ctx context.Context, input model.AdminInput, catalog []model.PermissionInput) error {
	return mapBootstrapWriteError(r.operate.BootstrapRoot(ctx, adminDataInput(input), permissionDataInputs(catalog)))
}
