package biz

import (
	"context"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

type BootstrapUsecase struct {
	bootstrap repository.BootstrapRepository
}

// NewBootstrapUsecase 创建受控 root 原子初始化用例。
func NewBootstrapUsecase(bootstrap repository.BootstrapRepository) *BootstrapUsecase {
	return &BootstrapUsecase{bootstrap: bootstrap}
}

// BootstrapRoot 在单一事务内同步权限并初始化唯一 root 管理员。
func (u *BootstrapUsecase) BootstrapRoot(ctx context.Context, username, displayName, password string) error {
	if strings.TrimSpace(username) == "" || len(password) < 12 {
		return model.NewError(model.ErrorInvalid, "INVALID_BOOTSTRAP", "root 用户名不能为空且密码至少 12 位")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return model.WrapError(model.ErrorInternal, "PASSWORD_HASH_FAILED", "服务暂时不可用", err)
	}
	input := model.AdminInput{Username: username, DisplayName: displayName, PasswordHash: string(hash), Status: model.StatusEnabled}
	return u.bootstrap.BootstrapRoot(ctx, input, PermissionCatalog)
}
