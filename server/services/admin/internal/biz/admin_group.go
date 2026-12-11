package biz

import (
	"context"
	"strings"

	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

type AdminGroupUsecase struct {
	groups repository.AdminGroupRepository
}

// NewAdminGroupUsecase 创建管理员组业务编排用例。
func NewAdminGroupUsecase(groups repository.AdminGroupRepository) *AdminGroupUsecase {
	return &AdminGroupUsecase{groups: groups}
}

// List 查询管理员组、权限及聚合管理员数量。
func (u *AdminGroupUsecase) List(ctx context.Context) ([]model.Group, error) {
	return u.groups.List(ctx)
}

// Create 校验权限码后在事务中创建管理员组。
func (u *AdminGroupUsecase) Create(ctx context.Context, input GroupInput) (*model.Group, error) {
	if err := validateGroupInput(input); err != nil {
		return nil, err
	}
	return u.groups.Create(ctx, input)
}

// Update 拒绝修改 root 管理员组并校验权限码。
func (u *AdminGroupUsecase) Update(ctx context.Context, id int, input GroupInput) (*model.Group, error) {
	group, err := u.groups.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if group.IsRoot {
		return nil, model.NewError(model.ErrorForbidden, "ROOT_PROTECTED", "root 管理员组不能通过普通接口修改")
	}
	if err = validateGroupInput(input); err != nil {
		return nil, err
	}
	return u.groups.Update(ctx, id, input)
}

// Delete 拒绝删除 root 管理员组。
func (u *AdminGroupUsecase) Delete(ctx context.Context, id int) error {
	group, err := u.groups.Get(ctx, id)
	if err != nil {
		return err
	}
	if group.IsRoot {
		return model.NewError(model.ErrorForbidden, "ROOT_PROTECTED", "root 管理员组不能删除")
	}
	return u.groups.Delete(ctx, id)
}

// validateGroupInput 校验管理员组名称及已发布权限码。
func validateGroupInput(input GroupInput) error {
	if strings.TrimSpace(input.Name) == "" {
		return model.NewError(model.ErrorInvalid, "INVALID_GROUP", "管理员组名称不能为空")
	}
	valid := make(map[string]bool, len(PermissionCatalog))
	for _, permission := range PermissionCatalog {
		valid[permission.Code] = true
	}
	for _, code := range input.PermissionCodes {
		if !valid[code] {
			return model.NewError(model.ErrorInvalid, "INVALID_PERMISSION", "包含未发布的权限")
		}
	}
	return nil
}
