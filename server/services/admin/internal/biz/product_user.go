package biz

import (
	"context"
	"strings"

	"golang.org/x/crypto/bcrypt"
	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

// ProductUserUsecase 负责管理端按当前所选产品 ID 维护对应产品子库的用户数据、操作日志与在线会话。
type ProductUserUsecase struct {
	users repository.ProductUserRepository
	cache *redisx.Cache
}

// NewProductUserUsecase 创建管理端产品用户业务用例，支持写操作后同步失效用户资料与鉴权状态缓存。
func NewProductUserUsecase(users repository.ProductUserRepository, cache *redisx.Cache) *ProductUserUsecase {
	return &ProductUserUsecase{users: users, cache: cache}
}

// List 按整数 productID 与组合筛选条件分页查询对应产品子库的用户列表。
func (u *ProductUserUsecase) List(ctx context.Context, productID int, filter model.ProductUserListFilter, page model.Page) ([]model.ProductUser, int, error) {
	if filter.Status != nil && !model.IsValidProductUserStatus(*filter.Status) {
		return nil, 0, model.NewError(model.ErrorInvalid, "INVALID_USER", "用户状态筛选值必须为 0(停用)、1(正常) 或 2(已注销)")
	}
	filter.Username = strings.TrimSpace(filter.Username)
	filter.Phone = strings.TrimSpace(filter.Phone)
	filter.Email = strings.ToLower(strings.TrimSpace(filter.Email))
	return u.users.List(ctx, productID, filter, page.Normalize())
}

// Get 按整数 productID 查询对应产品子库中的单个用户详情。
func (u *ProductUserUsecase) Get(ctx context.Context, productID, userID int) (model.ProductUser, error) {
	if userID <= 0 {
		return model.ProductUser{}, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	return u.users.GetByID(ctx, productID, userID)
}

// Create 在后台直接以账号密码创建产品用户（不受前台注册开关限制），支持同时设置手机号、邮箱、头像与备注。
func (u *ProductUserUsecase) Create(ctx context.Context, productID int, input model.ProductUserCreateInput, actor model.ProductUserActor) (model.ProductUser, error) {
	username, msg := sharedmodel.ValidateUsername(input.Username)
	if msg != "" {
		return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_USER", msg)
	}
	if msg := sharedmodel.ValidatePassword(input.Password); msg != "" {
		return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_USER", msg)
	}
	nickname := strings.TrimSpace(input.Nickname)
	if nickname == "" {
		nickname = username
	} else {
		var nickErr string
		nickname, nickErr = sharedmodel.ValidateNickname(nickname)
		if nickErr != "" {
			return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_USER", nickErr)
		}
	}
	avatar, avatarErr := sharedmodel.ValidateAvatarKey(input.Avatar)
	if avatarErr != "" {
		return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_USER", avatarErr)
	}
	phone, phoneErr := sharedmodel.ValidateOptionalPhone(input.Phone)
	if phoneErr != "" {
		return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_PHONE", phoneErr)
	}
	email, emailErr := sharedmodel.ValidateOptionalEmail(input.Email)
	if emailErr != "" {
		return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_EMAIL", emailErr)
	}
	remark, remarkErr := sharedmodel.ValidateRemark(input.Remark)
	if remarkErr != "" {
		return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_USER", remarkErr)
	}
	status := input.Status
	if status == 0 {
		status = model.ProductUserStatusEnabled
	}
	if !model.IsValidProductUserManageStatus(status) {
		return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_USER", "用户状态必须为 0(停用) 或 1(正常)")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return model.ProductUser{}, model.WrapError(model.ErrorInternal, "PASSWORD_HASH_FAILED", "服务暂时不可用", err)
	}
	return u.users.Create(ctx, productID, model.ProductUserCreateInput{
		Username: username,
		Nickname: nickname,
		Avatar:   avatar,
		Phone:    phone,
		Email:    email,
		Remark:   remark,
		Status:   status,
	}, string(hash), actor)
}

// Update 按整数 productID 更新产品子库用户的昵称、头像、手机号、邮箱、备注与状态，写后失效缓存。
func (u *ProductUserUsecase) Update(ctx context.Context, productID, userID int, input model.ProductUserUpdateInput, actor model.ProductUserActor) (model.ProductUser, error) {
	if userID <= 0 {
		return model.ProductUser{}, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	nickname, nickErr := sharedmodel.ValidateNickname(input.Nickname)
	if nickErr != "" {
		return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_USER", nickErr)
	}
	if !model.IsValidProductUserManageStatus(input.Status) {
		return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_USER", "用户状态必须为 0(停用) 或 1(正常)")
	}
	cleaned := model.ProductUserUpdateInput{
		Nickname:  nickname,
		Status:    input.Status,
		SetPhone:  input.SetPhone,
		SetEmail:  input.SetEmail,
		SetRemark: input.SetRemark,
	}
	if input.Avatar != nil {
		avatar, avatarErr := sharedmodel.ValidateAvatarKey(*input.Avatar)
		if avatarErr != "" {
			return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_USER", avatarErr)
		}
		cleaned.Avatar = &avatar
	}
	if input.SetPhone {
		phone, phoneErr := sharedmodel.ValidateOptionalPhone(input.Phone)
		if phoneErr != "" {
			return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_PHONE", phoneErr)
		}
		cleaned.Phone = phone
	}
	if input.SetEmail {
		email, emailErr := sharedmodel.ValidateOptionalEmail(input.Email)
		if emailErr != "" {
			return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_EMAIL", emailErr)
		}
		cleaned.Email = email
	}
	if input.SetRemark {
		remark, remarkErr := sharedmodel.ValidateRemark(input.Remark)
		if remarkErr != "" {
			return model.ProductUser{}, model.NewError(model.ErrorInvalid, "INVALID_USER", remarkErr)
		}
		cleaned.Remark = remark
	}
	updated, err := u.users.Update(ctx, productID, userID, cleaned, sharedmodel.UserOpAdminUpdate, actor)
	if err != nil {
		return model.ProductUser{}, err
	}
	u.invalidateUserCaches(ctx, productID, userID)
	return updated, nil
}

// ResetPassword 在后台重置指定用户密码，同事务吊销全部在线设备会话并失效缓存。
func (u *ProductUserUsecase) ResetPassword(ctx context.Context, productID, userID int, password string, actor model.ProductUserActor) error {
	if userID <= 0 {
		return model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	if msg := sharedmodel.ValidatePassword(password); msg != "" {
		return model.NewError(model.ErrorInvalid, "INVALID_USER", msg)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return model.WrapError(model.ErrorInternal, "PASSWORD_HASH_FAILED", "服务暂时不可用", err)
	}
	if err := u.users.ResetPassword(ctx, productID, userID, string(hash), actor); err != nil {
		return err
	}
	u.invalidateUserCaches(ctx, productID, userID)
	return nil
}

// Cancel 在后台注销指定用户：备份快照至操作日志、清空唯一值、吊销全部在线会话并失效缓存。
func (u *ProductUserUsecase) Cancel(ctx context.Context, productID, userID int, reason string, actor model.ProductUserActor) (model.ProductUser, error) {
	if userID <= 0 {
		return model.ProductUser{}, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	cancelled, err := u.users.Cancel(ctx, productID, userID, strings.TrimSpace(reason), actor)
	if err != nil {
		return model.ProductUser{}, err
	}
	u.invalidateUserCaches(ctx, productID, userID)
	return cancelled, nil
}

// ListOperationLogs 按游标分页查询指定用户的操作日志与注销备份记录。
func (u *ProductUserUsecase) ListOperationLogs(ctx context.Context, productID, userID, cursorID, limit int) (model.ProductUserOperationLogPage, error) {
	if userID <= 0 {
		return model.ProductUserOperationLogPage{}, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	return u.users.ListOperationLogs(ctx, productID, userID, cursorID, limit)
}

// ListSessions 分页查询指定用户的在线设备或历史登录会话列表。
func (u *ProductUserUsecase) ListSessions(ctx context.Context, productID, userID int, activeOnly bool, page model.Page) ([]model.ProductUserSession, int, error) {
	if userID <= 0 {
		return nil, 0, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	return u.users.ListSessions(ctx, productID, userID, activeOnly, page.Normalize())
}

// RevokeSessions 强制下线指定用户的单个或全部在线设备并同步失效鉴权状态缓存。
func (u *ProductUserUsecase) RevokeSessions(ctx context.Context, productID, userID int, sessionID string, actor model.ProductUserActor) error {
	if userID <= 0 {
		return model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	if err := u.users.RevokeSessions(ctx, productID, userID, strings.TrimSpace(sessionID), actor); err != nil {
		return err
	}
	u.invalidateUserCaches(ctx, productID, userID)
	return nil
}

// invalidateUserCaches 同时清除用户公开资料缓存、用户鉴权状态缓存与用户积分汇总缓存。
func (u *ProductUserUsecase) invalidateUserCaches(ctx context.Context, productID, userID int) {
	if u.cache == nil {
		return
	}
	_ = u.cache.Delete(ctx, rediskeys.ProductUser(productID, userID))
	_ = u.cache.Delete(ctx, rediskeys.ProductUserAuthState(productID, userID))
	_ = u.cache.Delete(ctx, rediskeys.UserPointsSummary(productID, userID))
}
