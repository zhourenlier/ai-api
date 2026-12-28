package commerce

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/api/internal/repository"
	"project.com/services/api/model"
)

const userMembershipCacheTTL = 2 * time.Minute

// MembershipUsecase 承载用户端个人实时会员查询（含 Redis 缓存与跨版本惰性降级）及授权历史查询逻辑。
type MembershipUsecase struct {
	memberships repository.MembershipRepository
	cache       *redisx.Cache
	logger      *slog.Logger
}

// NewMembershipUsecase 创建用户端会员业务用例。
func NewMembershipUsecase(memberships repository.MembershipRepository, cache *redisx.Cache, logger *slog.Logger) *MembershipUsecase {
	return &MembershipUsecase{memberships: memberships, cache: cache, logger: logger}
}

// GetMyMembership 读取当前用户的实时会员摘要（优先命中 Redis 缓存，遇到跨版本到期临界点自动回源重算刷新）。
func (u *MembershipUsecase) GetMyMembership(ctx context.Context, target model.ProductTarget, userID int) (model.ClientMembershipSummary, error) {
	if userID <= 0 {
		return model.ClientMembershipSummary{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "用户 ID 必须为正整数")
	}
	now := time.Now().UTC()
	cacheKey := rediskeys.UserMembership(target.ID, userID)
	if u.cache != nil {
		var cached model.ClientMembershipSummary
		if raw, err := u.cache.GetBytes(ctx, cacheKey); err == nil && json.Unmarshal(raw, &cached) == nil {
			needsRefresh := cached.Status == sharedmodel.MembershipStatusNormal &&
				cached.ExpireAt != nil && cached.ExpireAt.After(now) &&
				cached.VersionExpireAt != nil && !cached.VersionExpireAt.After(now)
			if !needsRefresh {
				isMember := sharedmodel.IsActiveMembership(cached.Status, cached.ExpireAt, now)
				cached.IsMember = isMember
				if !isMember {
					cached.Version = sharedmodel.MembershipVersionNone
				}
				return cached, nil
			}
		}
	}
	summary, _, err := u.memberships.GetOrRefreshByUserID(ctx, target.ID, userID, now)
	if err != nil {
		return model.ClientMembershipSummary{}, err
	}
	if u.cache != nil {
		_ = u.cache.SetJSON(ctx, cacheKey, summary, userMembershipCacheTTL)
	}
	return summary, nil
}

// ListMyGrants 分页查询当前登录用户的个人会员版本授权记录。
func (u *MembershipUsecase) ListMyGrants(ctx context.Context, target model.ProductTarget, userID, page, pageSize int) ([]model.ClientMembershipGrant, int, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	return u.memberships.ListMyGrants(ctx, target.ID, userID, (page-1)*pageSize, pageSize)
}
