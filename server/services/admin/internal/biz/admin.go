package biz

import (
	"context"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"project.com/conf"
	"project.com/pkg/redisx"
	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

type AdminUsecase struct {
	admins   repository.AdminRepository
	groups   repository.AdminGroupRepository
	config   *conf.Configs
	security *redisx.AdminSecurityStore
}

// NewAdminUsecase 创建管理员业务编排用例（含密码策略校验、2FA 重置与登录解锁）。
func NewAdminUsecase(admins repository.AdminRepository, groups repository.AdminGroupRepository, config *conf.Configs, security *redisx.AdminSecurityStore) *AdminUsecase {
	return &AdminUsecase{admins: admins, groups: groups, config: config, security: security}
}

// List 按筛选条件查询未逻辑删除的管理员，并附带实时登录锁定状态。
func (u *AdminUsecase) List(ctx context.Context, username string, status *int, page Page) ([]model.Admin, int, error) {
	if status != nil && !model.IsValidAdminStatus(*status) {
		return nil, 0, model.NewError(model.ErrorInvalid, "INVALID_STATUS", "管理员状态筛选值无效")
	}
	items, total, err := u.admins.List(ctx, username, status, page)
	if err != nil {
		return nil, 0, err
	}
	if u.security != nil {
		for i := range items {
			items[i].Locked, _ = u.security.IsLoginLocked(ctx, items[i].Username)
		}
	}
	return items, total, nil
}

// Get 查询指定管理员并附带实时登录锁定状态。
func (u *AdminUsecase) Get(ctx context.Context, id int) (*model.Admin, error) {
	item, err := u.admins.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if u.security != nil {
		item.Locked, _ = u.security.IsLoginLocked(ctx, item.Username)
	}
	return item, nil
}

// Create 校验输入、密码复杂度与 root 组保护后创建管理员，并只持久化密码哈希。
func (u *AdminUsecase) Create(ctx context.Context, input AdminInput) (*model.Admin, error) {
	if err := u.validateAdminInput(input, true); err != nil {
		return nil, err
	}
	if err := rejectRootGroups(ctx, u.groups, input.GroupIDs); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, model.WrapError(model.ErrorInternal, "PASSWORD_HASH_FAILED", "服务暂时不可用", err)
	}
	input.PasswordHash = string(hash)
	input.Password = ""
	return u.admins.Create(ctx, input, false)
}

// Update 拒绝修改 root 管理员，并批量校验目标组不能包含 root 组。
func (u *AdminUsecase) Update(ctx context.Context, id int, input AdminInput) (*model.Admin, error) {
	target, err := u.admins.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if target.IsRoot {
		return nil, model.NewError(model.ErrorForbidden, "ROOT_PROTECTED", "root 管理员不能通过普通接口修改")
	}
	if err = u.validateAdminInput(input, false); err != nil {
		return nil, err
	}
	if err = rejectRootGroups(ctx, u.groups, input.GroupIDs); err != nil {
		return nil, err
	}
	return u.admins.Update(ctx, id, input)
}

// ResetPassword 拒绝重置 root 密码，按密码策略校验后持久化哈希并使既有会话失效。
func (u *AdminUsecase) ResetPassword(ctx context.Context, id int, password string) error {
	target, err := u.admins.Get(ctx, id)
	if err != nil {
		return err
	}
	if target.IsRoot {
		return model.NewError(model.ErrorForbidden, "ROOT_PROTECTED", "root 管理员不能通过普通接口重置密码")
	}
	if err = validateAdminPassword(u.passwordPolicy(), password); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return model.WrapError(model.ErrorInternal, "PASSWORD_HASH_FAILED", "服务暂时不可用", err)
	}
	return u.admins.ResetPassword(ctx, id, string(hash))
}

// ResetTOTP 拒绝重置 root 2FA，清除目标普通管理员的 TOTP 绑定并递增令牌版本。
func (u *AdminUsecase) ResetTOTP(ctx context.Context, id int) error {
	target, err := u.admins.Get(ctx, id)
	if err != nil {
		return err
	}
	if target.IsRoot {
		return model.NewError(model.ErrorForbidden, "ROOT_PROTECTED", "root 管理员不能通过普通接口重置两步验证")
	}
	if u.security != nil {
		u.security.DeletePendingTOTP(ctx, id)
	}
	return u.admins.ClearTOTP(ctx, id)
}

// Unlock 清空目标管理员在 Redis 中的登录失败计数与锁定状态。
func (u *AdminUsecase) Unlock(ctx context.Context, id int) error {
	target, err := u.admins.Get(ctx, id)
	if err != nil {
		return err
	}
	if u.security != nil {
		u.security.ClearLoginFailures(ctx, target.Username)
	}
	return nil
}

// Delete 拒绝删除 root 管理员并执行逻辑删除。
func (u *AdminUsecase) Delete(ctx context.Context, id int) error {
	target, err := u.admins.Get(ctx, id)
	if err != nil {
		return err
	}
	if target.IsRoot {
		return model.NewError(model.ErrorForbidden, "ROOT_PROTECTED", "root 管理员不能删除")
	}
	return u.admins.SoftDelete(ctx, id)
}

// passwordPolicy 读取生效的管理员密码策略配置。
func (u *AdminUsecase) passwordPolicy() conf.AdminPasswordPolicy {
	if u.config != nil {
		return u.config.AdminSecurity.Password
	}
	return conf.AdminPasswordPolicy{MinLength: 12, MinCharClasses: 3, MaxAgeDays: 90}
}

// validateAdminInput 校验管理员创建或更新时的基础业务与密码策略约束。
func (u *AdminUsecase) validateAdminInput(input AdminInput, create bool) error {
	if strings.TrimSpace(input.DisplayName) == "" || (create && strings.TrimSpace(input.Username) == "") {
		return model.NewError(model.ErrorInvalid, "INVALID_ADMIN", "用户名和显示名称不能为空")
	}
	if create {
		if err := validateAdminPassword(u.passwordPolicy(), input.Password); err != nil {
			return err
		}
	}
	if input.Status != model.StatusEnabled && input.Status != model.StatusDisabled {
		return model.NewError(model.ErrorInvalid, "INVALID_STATUS", "管理员状态无效")
	}
	return nil
}

// rejectRootGroups 一次查询全部目标组并阻止普通管理员被分配到 root 组。
func rejectRootGroups(ctx context.Context, groups repository.AdminGroupRepository, ids []int) error {
	items, err := groups.GetMany(ctx, ids)
	if err != nil {
		return err
	}
	for _, group := range items {
		if group.IsRoot {
			return model.NewError(model.ErrorForbidden, "ROOT_PROTECTED", "root 管理员组不能通过普通接口分配")
		}
	}
	return nil
}
