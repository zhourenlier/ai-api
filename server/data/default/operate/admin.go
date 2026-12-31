// Package operate 组合主库表级 Provider，集中编排跨表原子事务操作。
package operate

import (
	"context"
	"errors"
	"time"

	"github.com/google/wire"
	data "project.com/data/default"
	"project.com/data/default/ent"
)

var ProviderSet = wire.NewSet(NewAdminOperateProvider, NewMaintenanceNoticeOperateProvider)

var (
	ErrPermissionCodesMissing = errors.New("one or more permission codes do not exist")
	ErrAdminExists            = errors.New("administrator already exists")
)

type AdminOperateProvider struct {
	data *data.Data
}

// NewAdminOperateProvider 组合管理员域的表级 Provider 处理跨表事务。
func NewAdminOperateProvider(dataLayer *data.Data) *AdminOperateProvider {
	return &AdminOperateProvider{data: dataLayer}
}

// permissionIDs 批量解析权限码，并要求输入中的每个唯一权限码均存在。
func permissionIDs(ctx context.Context, provider *data.PermissionProvider, codes []string) ([]int, error) {
	unique := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		unique[code] = struct{}{}
	}
	permissions, err := provider.FindByCodes(ctx, codes)
	if err != nil {
		return nil, err
	}
	if len(permissions) != len(unique) {
		return nil, ErrPermissionCodesMissing
	}
	ids := make([]int, 0, len(permissions))
	for _, permission := range permissions {
		ids = append(ids, permission.ID)
	}
	return ids, nil
}

// CreateGroup 在单一事务中创建管理员组及权限关联，任一步失败必须回滚。
func (p *AdminOperateProvider) CreateGroup(ctx context.Context, input data.GroupInput, permissionCodes []string) (*ent.AdminGroup, error) {
	var result *ent.AdminGroup
	err := p.data.WithTransactionProviders(ctx, func(providers *data.TransactionProviders) error {
		ids, err := permissionIDs(ctx, providers.Permissions, permissionCodes)
		if err != nil {
			return err
		}
		input.PermissionIDs = ids
		result, err = providers.Groups.Create(ctx, input, false)
		return err
	})
	return result, err
}

// UpdateGroup 在单一事务中更新管理员组及权限关联，任一步失败必须回滚。
func (p *AdminOperateProvider) UpdateGroup(ctx context.Context, id int, input data.GroupInput, permissionCodes []string) (*ent.AdminGroup, error) {
	var result *ent.AdminGroup
	err := p.data.WithTransactionProviders(ctx, func(providers *data.TransactionProviders) error {
		ids, err := permissionIDs(ctx, providers.Permissions, permissionCodes)
		if err != nil {
			return err
		}
		group, err := providers.Groups.Get(ctx, id)
		if err != nil {
			return err
		}
		input.PermissionIDs = ids
		result, err = providers.Groups.Update(ctx, id, input, group.IsRoot)
		return err
	})
	return result, err
}

// EnsureRootGroup 获取或创建唯一 root 组，并绑定全部已发布权限。
func (p *AdminOperateProvider) EnsureRootGroup(ctx context.Context) (*ent.AdminGroup, error) {
	var result *ent.AdminGroup
	err := p.data.WithTransactionProviders(ctx, func(providers *data.TransactionProviders) error {
		var err error
		result, err = ensureRootGroup(ctx, providers.Groups, providers.Permissions)
		return err
	})
	return result, err
}

// ensureRootGroup 在当前事务中创建或刷新 root 组的完整权限集合。
func ensureRootGroup(ctx context.Context, groups *data.AdminGroupProvider, permissions *data.PermissionProvider) (*ent.AdminGroup, error) {
	group, err := groups.FindRoot(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return nil, err
	}
	missing := ent.IsNotFound(err)
	items, err := permissions.List(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(items))
	for _, permission := range items {
		ids = append(ids, permission.ID)
	}
	if missing || group == nil {
		return groups.Create(ctx, data.GroupInput{Name: "root", Description: "受保护的最高权限组", PermissionIDs: ids, AllProducts: true}, true)
	}
	return groups.Update(ctx, group.ID, data.GroupInput{Name: group.Name, Description: group.Description, PermissionIDs: ids, AllProducts: true}, true)
}

// BootstrapRoot 在一个事务内同步权限目录、确保 root 组并创建唯一 root 管理员。
func (p *AdminOperateProvider) BootstrapRoot(ctx context.Context, input data.AdminInput, catalog []data.PermissionInput) error {
	return p.data.WithTransactionProviders(ctx, func(providers *data.TransactionProviders) error {
		admins, groups, permissions := providers.Admins, providers.Groups, providers.Permissions
		if _, err := admins.FindByUsername(ctx, input.Username); err == nil {
			return ErrAdminExists
		} else if !ent.IsNotFound(err) {
			return err
		}
		if err := permissions.Upsert(ctx, catalog); err != nil {
			return err
		}
		group, err := ensureRootGroup(ctx, groups, permissions)
		if err != nil {
			return err
		}
		input.GroupIDs = []int{group.ID}
		_, err = admins.Create(ctx, input, true)
		return err
	})
}

// EnsureDefaultAdminAndPermissions 幂等同步全量权限目录、刷新 root 超级管理员组权限，并在默认管理员缺失时创建（已存在时绝不覆盖密码）。
func (p *AdminOperateProvider) EnsureDefaultAdminAndPermissions(ctx context.Context, input data.AdminInput, catalog []data.PermissionInput) (bool, error) {
	createdAdmin := false
	err := p.data.WithTransactionProviders(ctx, func(providers *data.TransactionProviders) error {
		admins, groups, permissions := providers.Admins, providers.Groups, providers.Permissions
		if err := permissions.Upsert(ctx, catalog); err != nil {
			return err
		}
		group, err := ensureRootGroup(ctx, groups, permissions)
		if err != nil {
			return err
		}
		if _, err := admins.FindByUsername(ctx, input.Username); err == nil {
			return nil
		} else if !ent.IsNotFound(err) {
			return err
		}
		input.GroupIDs = []int{group.ID}
		if _, err := admins.Create(ctx, input, true); err != nil {
			return err
		}
		createdAdmin = true
		return nil
	})
	return createdAdmin, err
}

// PurgeLogs 在事务中清理超过各自保留期的审计与登录日志。
func (p *AdminOperateProvider) PurgeLogs(ctx context.Context, operationBefore, loginBefore time.Time) (int, int, error) {
	var operations, logins int
	err := p.data.WithTransactionProviders(ctx, func(providers *data.TransactionProviders) error {
		operationLogs, loginLogs := providers.OperationLogs, providers.LoginLogs
		var err error
		operations, err = operationLogs.PurgeBefore(ctx, operationBefore)
		if err != nil {
			return err
		}
		logins, err = loginLogs.PurgeBefore(ctx, loginBefore)
		return err
	})
	return operations, logins, err
}
