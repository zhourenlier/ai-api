package biz

import (
	"context"
	"strings"

	"golang.org/x/crypto/bcrypt"
	sharedmodel "project.com/model"
	"project.com/services/api/model"
)

// UpdateProfile 允许已登录用户自助修改昵称与头像，同事务写入操作日志并失效资料缓存。
func (u *UserUsecase) UpdateProfile(ctx context.Context, target model.ProductTarget, userID int, input model.UserProfileUpdateInput) (model.User, error) {
	if userID <= 0 {
		return model.User{}, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	cleaned := model.UserProfileUpdateInput{
		IP:           input.IP,
		OperatorType: input.OperatorType,
		ClientID:     input.ClientID,
	}
	hasNick := false
	hasAvatar := false
	if input.Nickname != nil {
		nick, msg := sharedmodel.ValidateNickname(*input.Nickname)
		if msg != "" {
			return model.User{}, model.NewError(model.ErrorInvalid, "INVALID_USER", msg)
		}
		cleaned.Nickname = &nick
		hasNick = true
	}
	if input.Avatar != nil {
		avatar, msg := sharedmodel.ValidateAvatarKey(*input.Avatar)
		if msg != "" {
			return model.User{}, model.NewError(model.ErrorInvalid, "INVALID_USER", msg)
		}
		cleaned.Avatar = &avatar
		hasAvatar = true
	}
	if !hasNick && !hasAvatar {
		return model.User{}, model.NewError(model.ErrorInvalid, "INVALID_USER", "请至少提供昵称或头像中的一项")
	}
	opType := sharedmodel.UserOpUpdateProfile
	if hasNick && !hasAvatar {
		opType = sharedmodel.UserOpUpdateNickname
	} else if !hasNick && hasAvatar {
		opType = sharedmodel.UserOpUpdateAvatar
	}
	updated, err := u.users.UpdateProfile(ctx, target.ID, userID, cleaned, opType)
	if err != nil {
		return model.User{}, err
	}
	u.invalidateUserProfileCache(ctx, target.ID, userID)
	return updated, nil
}

// ChangePassword 校验旧密码后更新密码哈希、吊销除当前设备外全部其他会话并刷新鉴权缓存。
func (u *UserUsecase) ChangePassword(ctx context.Context, target model.ProductTarget, userID int, input model.UserPasswordChangeInput) error {
	if input.OldPassword == "" {
		return model.NewError(model.ErrorInvalid, "INVALID_OLD_PASSWORD", "原密码不能为空")
	}
	if msg := sharedmodel.ValidatePassword(input.NewPassword); msg != "" {
		return model.NewError(model.ErrorInvalid, "INVALID_USER", msg)
	}
	record, err := u.users.GetAuthByID(ctx, target.ID, userID)
	if err != nil {
		return err
	}
	if record.User.Status == model.UserStatusCancelled {
		return model.NewError(model.ErrorConflict, "USER_CANCELLED", "该账号已注销")
	}
	if record.PasswordHash == "" {
		return model.NewError(model.ErrorInvalid, "PASSWORD_NOT_SET", "当前账号尚未设置登录密码")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(record.PasswordHash), []byte(input.OldPassword)); err != nil {
		return model.NewError(model.ErrorInvalid, "INVALID_OLD_PASSWORD", "原密码错误")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return model.WrapError(model.ErrorInternal, "PASSWORD_HASH_FAILED", "服务暂时不可用", err)
	}
	if err := u.users.ChangePassword(ctx, target.ID, userID, string(hash), input.SessionID, input.IP); err != nil {
		return err
	}
	u.invalidateAuthStateCache(ctx, target.ID, userID)
	return nil
}

// CancelSelf 校验当前密码后执行用户自助注销：备份整行快照至操作日志、清空唯一联系字段、吊销全部会话并清除缓存。
func (u *UserUsecase) CancelSelf(ctx context.Context, target model.ProductTarget, userID int, input model.UserCancelInput) error {
	if input.Password == "" {
		return model.NewError(model.ErrorInvalid, "INVALID_OLD_PASSWORD", "注销账号必须验证当前密码")
	}
	record, err := u.users.GetAuthByID(ctx, target.ID, userID)
	if err != nil {
		return err
	}
	if record.User.Status == model.UserStatusCancelled {
		return model.NewError(model.ErrorConflict, "USER_CANCELLED", "该账号已注销")
	}
	if record.PasswordHash == "" {
		return model.NewError(model.ErrorInvalid, "PASSWORD_NOT_SET", "当前账号尚未设置登录密码")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(record.PasswordHash), []byte(input.Password)); err != nil {
		return model.NewError(model.ErrorInvalid, "INVALID_OLD_PASSWORD", "当前密码错误")
	}
	if err := u.users.Cancel(ctx, target.ID, userID, strings.TrimSpace(input.Reason), input.IP); err != nil {
		return err
	}
	u.invalidateUserProfileCache(ctx, target.ID, userID)
	u.invalidateAuthStateCache(ctx, target.ID, userID)
	u.invalidateUserPointsSummaryCache(ctx, target.ID, userID)
	return nil
}
