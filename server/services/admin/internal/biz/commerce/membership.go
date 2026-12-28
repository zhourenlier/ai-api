package commerce

import (
	"context"
	"log/slog"
	"strings"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	commercerepo "project.com/services/admin/internal/repository/commerce"
	"project.com/services/admin/model"
)

// MembershipUsecase 承载管理端查看用户会员状态、管理员手动发放版本授权与撤销回收业务逻辑，并在写后主动失效 Redis 缓存。
type MembershipUsecase struct {
	memberships commercerepo.MembershipRepository
	cache       *redisx.Cache
	logger      *slog.Logger
}

// NewMembershipUsecase 创建管理端会员管理业务用例。
func NewMembershipUsecase(memberships commercerepo.MembershipRepository, cache *redisx.Cache, logger *slog.Logger) *MembershipUsecase {
	return &MembershipUsecase{memberships: memberships, cache: cache, logger: logger}
}

// GetUserMembership 获取指定用户在当前产品下的实时会员状态（含永久/定期判定与惰性降级）。
func (u *MembershipUsecase) GetUserMembership(ctx context.Context, productID, userID int) (model.UserMembership, error) {
	if userID <= 0 {
		return model.UserMembership{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "用户 ID 必须为正整数")
	}
	return u.memberships.GetUserMembership(ctx, productID, userID, time.Now().UTC())
}

// ListGrants 按多维条件分页查询会员套餐版本授权记录账本。
func (u *MembershipUsecase) ListGrants(ctx context.Context, productID int, filter model.MembershipGrantListFilter, page model.Page) ([]model.MembershipGrant, int, error) {
	return u.memberships.ListGrants(ctx, productID, filter, page.Normalize())
}

// GrantByAdmin 由管理员手动向指定用户授予 1~4 版本的定期或永久会员，并在成功后主动清理用户会员 Redis 缓存。
func (u *MembershipUsecase) GrantByAdmin(ctx context.Context, productID int, input model.MembershipGrantCreateInput) (model.MembershipGrant, model.UserMembership, error) {
	if input.UserID <= 0 {
		return model.MembershipGrant{}, model.UserMembership{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "用户 ID 必须为正整数")
	}
	if !sharedmodel.IsValidMembershipVersion(input.Version) {
		return model.MembershipGrant{}, model.UserMembership{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "会员版本仅允许 1(标准)、2(高级)、3(超级)、4(旗舰)")
	}
	input.DurationUnit = strings.ToLower(strings.TrimSpace(input.DurationUnit))
	if !sharedmodel.IsValidPlanDurationUnit(input.DurationUnit) {
		return model.MembershipGrant{}, model.UserMembership{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "时长单位仅支持 day、month、year、lifetime")
	}
	if input.DurationUnit == sharedmodel.PlanDurationUnitLifetime {
		input.DurationValue = 0
	} else if input.DurationValue <= 0 {
		return model.MembershipGrant{}, model.UserMembership{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "非永久授权的时长数值必须大于 0")
	}
	input.Remark = strings.TrimSpace(input.Remark)
	if len([]rune(input.Remark)) > 255 {
		return model.MembershipGrant{}, model.UserMembership{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "备注不能超过 255 个字符")
	}
	grant, member, err := u.memberships.GrantByAdmin(ctx, productID, input, time.Now().UTC())
	if err != nil {
		return model.MembershipGrant{}, model.UserMembership{}, err
	}
	u.invalidateUserMembershipCache(ctx, productID, input.UserID)
	return grant, member, nil
}

// RevokeGrant 撤销指定有效会员授权记录，重算回退用户会员状态并主动清理 Redis 缓存。
func (u *MembershipUsecase) RevokeGrant(ctx context.Context, productID, grantID, operatorAdminID int, remark string) (model.UserMembership, error) {
	if grantID <= 0 {
		return model.UserMembership{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "授权记录 ID 必须为正整数")
	}
	remark = strings.TrimSpace(remark)
	if len([]rune(remark)) > 255 {
		return model.UserMembership{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "回收备注不能超过 255 个字符")
	}
	userID, member, err := u.memberships.RevokeGrant(ctx, productID, grantID, operatorAdminID, remark, time.Now().UTC())
	if err != nil {
		return model.UserMembership{}, err
	}
	u.invalidateUserMembershipCache(ctx, productID, userID)
	return member, nil
}

// invalidateUserMembershipCache 在授权或撤销后使用独立短超时上下文清理用户会员缓存，避免请求取消导致脏读。
func (u *MembershipUsecase) invalidateUserMembershipCache(ctx context.Context, productID, userID int) {
	if u.cache == nil || userID <= 0 {
		return
	}
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := u.cache.Delete(cacheCtx, rediskeys.UserMembership(productID, userID)); err != nil && u.logger != nil {
		u.logger.Warn("invalidate user membership cache failed", "product_id", productID, "user_id", userID, "error", err)
	}
}
