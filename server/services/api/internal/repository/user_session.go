package repository

import (
	"context"
	"errors"
	"time"

	productdata "project.com/data/product"
	productent "project.com/data/product/ent"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/api/model"
	"project.com/services/common"
)

// UserSessionRepository 定义用户端登录建会话、双 Token 刷新轮换与退出登录的仓储接口。
type UserSessionRepository interface {
	CreateLoginSession(ctx context.Context, productID int, input model.CreateSessionInput) error
	RefreshSession(ctx context.Context, productID int, input model.RefreshSessionInput) (model.RefreshSessionResult, error)
	RevokeSession(ctx context.Context, productID, userID int, sessionID string, reason int) error
}

type userSessionRepository struct {
	manager *productdata.ProductDBManager
	cache   *redisx.Cache
}

// NewUserSessionRepository 创建用户端多产品会话仓储实现。
func NewUserSessionRepository(manager *productdata.ProductDBManager, cache *redisx.Cache) UserSessionRepository {
	return &userSessionRepository{manager: manager, cache: cache}
}

// NewUserAuthStateLoader 创建供鉴权中间件使用的只读在线会话状态加载器（带 10 分钟 Redis 缓存与降级回源）。
func NewUserAuthStateLoader(manager *productdata.ProductDBManager, cache *redisx.Cache) common.UserAuthStateLoader {
	return &userSessionRepository{manager: manager, cache: cache}
}

// CreateLoginSession 在目标产品子库单事务创建新会话、按上限挤掉最早设备并更新 last_login_at。
func (r *userSessionRepository) CreateLoginSession(ctx context.Context, productID int, input model.CreateSessionInput) error {
	db, err := r.manager.Get(ctx, productID)
	if err != nil {
		return mapProductDBOpenError(err)
	}
	_, err = db.CreateLoginSession(ctx, productdata.CreateLoginSessionInput{
		SessionID:        input.SessionID,
		UserID:           input.UserID,
		DeviceCode:       input.DeviceCode,
		Os:               input.Os,
		IP:               input.IP,
		UserAgent:        input.UserAgent,
		LoginWay:         input.LoginWay,
		RefreshHash:      input.RefreshHash,
		RefreshExpiresAt: input.RefreshExpiresAt,
		MaxDevices:       input.MaxDevices,
	})
	return mapSessionError(err)
}

// RefreshSession 在目标产品子库单事务校验并轮换刷新凭证（含宽限期幂等重试与过期重放安全吊销）。
func (r *userSessionRepository) RefreshSession(ctx context.Context, productID int, input model.RefreshSessionInput) (model.RefreshSessionResult, error) {
	db, err := r.manager.Get(ctx, productID)
	if err != nil {
		return model.RefreshSessionResult{}, mapProductDBOpenError(err)
	}
	res, err := db.RefreshSession(ctx, productdata.RefreshSessionInput{
		SessionID:      input.SessionID,
		DeviceCode:     input.DeviceCode,
		PresentedHash:  input.PresentedHash,
		NewRefreshHash: input.NewRefreshHash,
		RefreshTTL:     input.RefreshTTL,
		RefreshGrace:   input.RefreshGrace,
		SessionMaxLife: input.SessionMaxLife,
		Now:            input.Now,
	})
	if err != nil {
		return model.RefreshSessionResult{UserID: res.UserID}, mapSessionError(err)
	}
	return model.RefreshSessionResult{
		UserID:           res.UserID,
		Gen:              res.Gen,
		RefreshExpiresAt: res.Session.RefreshExpiresAt,
	}, nil
}

// RevokeSession 吊销目标产品子库中指定用户的单个会话。
func (r *userSessionRepository) RevokeSession(ctx context.Context, productID, userID int, sessionID string, reason int) error {
	db, err := r.manager.Get(ctx, productID)
	if err != nil {
		return mapProductDBOpenError(err)
	}
	return mapSessionError(db.RevokeUserSession(ctx, userID, sessionID, reason))
}

// LoadAuthState 优先从 Redis 读取用户的账号状态与在线会话集合，缓存未命中或 Redis 异常时回源产品子库。
func (r *userSessionRepository) LoadAuthState(ctx context.Context, productID, userID int) (common.UserAuthState, bool, error) {
	return redisx.GetOrLoad(ctx, r.cache, rediskeys.ProductUserAuthState(productID, userID), redisx.CacheOptions{
		TTL:     10 * time.Minute,
		NullTTL: 10 * time.Second,
	}, func(loadCtx context.Context) (common.UserAuthState, bool, error) {
		return r.loadAuthStateFromDB(loadCtx, productID, userID)
	})
}

// ReloadAuthState 绕过缓存直接从产品子库查询最新账号与在线会话状态，并覆盖回写 Redis 缓存以消除并发回填竞态。
func (r *userSessionRepository) ReloadAuthState(ctx context.Context, productID, userID int) (common.UserAuthState, bool, error) {
	state, found, err := r.loadAuthStateFromDB(ctx, productID, userID)
	if err != nil {
		return common.UserAuthState{}, false, err
	}
	if r.cache != nil {
		key := rediskeys.ProductUserAuthState(productID, userID)
		if found {
			_ = r.cache.SetJSON(ctx, key, state, 10*time.Minute)
		} else {
			_ = r.cache.SetNull(ctx, key, 10*time.Second)
		}
	}
	return state, found, nil
}

// loadAuthStateFromDB 从目标产品子库读取用户启用状态与当前所有有效会话集合。
func (r *userSessionRepository) loadAuthStateFromDB(ctx context.Context, productID, userID int) (common.UserAuthState, bool, error) {
	db, err := r.manager.Get(ctx, productID)
	if err != nil {
		return common.UserAuthState{}, false, err
	}
	u, err := db.Users().GetByID(ctx, userID)
	if err != nil {
		if productent.IsNotFound(err) {
			return common.UserAuthState{}, false, nil
		}
		return common.UserAuthState{}, false, err
	}
	sessions, err := db.UserSessions().ListActiveByUser(ctx, userID, time.Now())
	if err != nil {
		return common.UserAuthState{}, false, err
	}
	active := make(map[string]common.UserSessionAuthState, len(sessions))
	for _, s := range sessions {
		active[s.ID] = common.UserSessionAuthState{
			Gen:            s.TokenGen,
			PrevValidUntil: s.PrevValidUntil,
		}
	}
	return common.UserAuthState{
		Status:   u.Status,
		Sessions: active,
	}, true, nil
}

// LoadRevokeReason 在会话不在线时按主键查询吊销原因，以精准区分被挤下线与其他吊销。
func (r *userSessionRepository) LoadRevokeReason(ctx context.Context, productID int, sessionID string) (int, error) {
	db, err := r.manager.Get(ctx, productID)
	if err != nil {
		return 0, err
	}
	sess, err := db.UserSessions().GetByID(ctx, sessionID)
	if err != nil {
		return 0, err
	}
	if sess.RevokeReason == nil {
		return 0, nil
	}
	return *sess.RevokeReason, nil
}

// mapSessionError 将产品库会话事务错误映射为用户端稳定领域错误码。
func mapSessionError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, productdata.ErrUserCancelled):
		return model.NewError(model.ErrorConflict, "USER_CANCELLED", "该账号已注销")
	case errors.Is(err, productdata.ErrSessionUserDisabled):
		return model.NewError(model.ErrorForbidden, "USER_DISABLED", "该账号已被停用")
	case errors.Is(err, productdata.ErrRefreshTokenReused):
		return model.NewError(model.ErrorUnauthorized, "REFRESH_TOKEN_REUSED", "检测到刷新凭证异常复用，当前会话已安全下线，请重新登录")
	case errors.Is(err, productdata.ErrSessionInvalid):
		return model.NewError(model.ErrorUnauthorized, "REFRESH_TOKEN_INVALID", "刷新凭证无效或已过期，请重新登录")
	default:
		return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
}
