package biz

import (
	"context"
	"strings"

	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

// ProductUserUsecase 负责管理端按当前所选产品 ID 查看与维护对应产品子库的用户数据。
type ProductUserUsecase struct {
	users repository.ProductUserRepository
	cache *redisx.Cache
}

// NewProductUserUsecase 创建管理端产品用户业务用例，支持修改用户后同步失效 Redis 热点缓存。
func NewProductUserUsecase(users repository.ProductUserRepository, cache *redisx.Cache) *ProductUserUsecase {
	return &ProductUserUsecase{users: users, cache: cache}
}

// List 按整数 productID 与可选整数状态分页查询对应产品子库的用户列表。
func (u *ProductUserUsecase) List(ctx context.Context, productID int, username string, status *int, page model.Page) ([]model.ProductUser, int, error) {
	if status != nil && !model.IsValidProductUserStatus(*status) {
		return nil, 0, model.NewError(model.ErrorInvalid, "INVALID_USER", "用户状态筛选值必须为 0(停用) 或 1(正常)")
	}
	return u.users.List(ctx, productID, strings.TrimSpace(username), status, page.Normalize())
}

// Get 按整数 productID 查询对应产品子库中的单个用户详情。
func (u *ProductUserUsecase) Get(ctx context.Context, productID, userID int) (model.ProductUser, error) {
	if userID <= 0 {
		return model.ProductUser{}, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	return u.users.GetByID(ctx, productID, userID)
}

// Update 按整数 productID 更新对应产品子库中指定用户的昵称与状态。
func (u *ProductUserUsecase) Update(ctx context.Context, productID, userID int, input model.ProductUserUpdateInput) (model.ProductUser, error) {
	if userID <= 0 {
		return model.ProductUser{}, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	input.Nickname = strings.TrimSpace(input.Nickname)
	if input.Nickname == "" || len(input.Nickname) > 64 {
		return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_USER", "用户昵称不能为空且不超过 64 字符")
	}
	if !model.IsValidProductUserStatus(input.Status) {
		return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_USER", "用户状态必须为 0(停用) 或 1(正常)")
	}
	updated, err := u.users.Update(ctx, productID, userID, input)
	if err != nil {
		return model.ProductUser{}, err
	}
	if u.cache != nil {
		_ = u.cache.Delete(ctx, rediskeys.ProductUser(productID, userID))
	}
	return updated, nil
}
