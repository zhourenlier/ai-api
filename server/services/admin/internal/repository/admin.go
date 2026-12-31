package repository

import (
	"context"

	data "project.com/data/default"
	"project.com/services/admin/model"
)

type AdminRepository interface {
	Get(context.Context, int) (*model.Admin, error)
	List(context.Context, string, *int, model.Page) ([]model.Admin, int, error)
	Create(context.Context, model.AdminInput, bool) (*model.Admin, error)
	Update(context.Context, int, model.AdminInput) (*model.Admin, error)
	ResetPassword(context.Context, int, string) error
	ClearTOTP(context.Context, int) error
	SoftDelete(context.Context, int) error
}

type adminRepository struct{ admins *data.AdminProvider }

// NewAdminRepository 创建持久化无关的管理员仓储。
func NewAdminRepository(admins *data.AdminProvider) AdminRepository {
	return &adminRepository{admins: admins}
}

// Get 查询管理员并将 Ent 实体映射为领域模型。
func (r *adminRepository) Get(ctx context.Context, id int) (*model.Admin, error) {
	item, err := r.admins.Get(ctx, id)
	if err != nil {
		return nil, mapReadError(err)
	}
	return adminModel(item), nil
}

// List 分页查询管理员并隔离 Ent 类型。
func (r *adminRepository) List(ctx context.Context, username string, status *int, page model.Page) ([]model.Admin, int, error) {
	items, total, err := r.admins.List(ctx, username, status, pageData(page))
	if err != nil {
		return nil, 0, mapInternalError(err)
	}
	result := make([]model.Admin, 0, len(items))
	for _, item := range items {
		result = append(result, *adminModel(item))
	}
	return result, total, nil
}

// Create 创建管理员；唯一键冲突映射为稳定冲突错误。
func (r *adminRepository) Create(ctx context.Context, input model.AdminInput, root bool) (*model.Admin, error) {
	item, err := r.admins.Create(ctx, adminDataInput(input), root)
	if err != nil {
		return nil, mapWriteError(err, "ADMIN_EXISTS", "管理员用户名已存在")
	}
	return adminModel(item), nil
}

// Update 更新管理员资料和组关联。
func (r *adminRepository) Update(ctx context.Context, id int, input model.AdminInput) (*model.Admin, error) {
	item, err := r.admins.Update(ctx, id, adminDataInput(input))
	if err != nil {
		return nil, mapWriteError(err, "INVALID_GROUP_REFERENCE", "管理员组不存在")
	}
	return adminModel(item), nil
}

// ResetPassword 更新密码哈希并提升令牌版本。
func (r *adminRepository) ResetPassword(ctx context.Context, id int, hash string) error {
	return mapMutationError(r.admins.ResetPassword(ctx, id, hash))
}

// ClearTOTP 关闭并清空管理员 TOTP 密钥且递增令牌版本。
func (r *adminRepository) ClearTOTP(ctx context.Context, id int) error {
	return mapMutationError(r.admins.ClearTOTP(ctx, id))
}

// SoftDelete 逻辑删除管理员并提升令牌版本。
func (r *adminRepository) SoftDelete(ctx context.Context, id int) error {
	return mapMutationError(r.admins.SoftDelete(ctx, id))
}
