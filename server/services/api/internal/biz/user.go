package biz

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/auth"
	"project.com/pkg/messaging"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/api/internal/repository"
	"project.com/services/api/model"
)

// UserEventPublisher 定义用户端业务层发布异步事件的窄接口。
type UserEventPublisher interface {
	Publish(ctx context.Context, event messaging.Event, queueMode, productKey string) error
}

// UserTokenIssuer 定义客户端用户 Access JWT 签发窄接口，解耦业务层与具体认证实现。
type UserTokenIssuer interface {
	IssueUser(input auth.UserTokenInput) (string, time.Time, error)
}

// UserUsecase 负责单个产品子库中的 C 端用户注册、公开信息查询、自助修改资料/密码、注销及会话登录/刷新编排。
type UserUsecase struct {
	users      repository.UserRepository
	sessions   repository.UserSessionRepository
	authConfig *AuthConfigUsecase
	sms        *SmsUsecase
	email      *EmailUsecase
	publisher  UserEventPublisher
	issuer     UserTokenIssuer
	tokenCfg   conf.UserToken
	cache      *redisx.Cache
	locker     *redisx.Locker
	rateGuard  *IdentityRateGuard
}

// NewUserUsecase 创建带注册开关校验、短信/邮箱验证码登录、会话管理、双 Token 配置与缓存能力的用户端用户业务用例。
func NewUserUsecase(
	users repository.UserRepository,
	sessions repository.UserSessionRepository,
	authConfig *AuthConfigUsecase,
	sms *SmsUsecase,
	email *EmailUsecase,
	publisher UserEventPublisher,
	issuer UserTokenIssuer,
	cfg *conf.Configs,
	cache *redisx.Cache,
	locker *redisx.Locker,
	rateGuard *IdentityRateGuard,
) *UserUsecase {
	var tokenCfg conf.UserToken
	if cfg != nil {
		tokenCfg = cfg.UserToken
	}
	if tokenCfg.AccessTTL <= 0 {
		tokenCfg.AccessTTL = 2 * time.Hour
	}
	if tokenCfg.RefreshTTL <= 0 {
		tokenCfg.RefreshTTL = 30 * 24 * time.Hour
	}
	if tokenCfg.RefreshGrace <= 0 {
		tokenCfg.RefreshGrace = 10 * time.Minute
	}
	return &UserUsecase{
		users:      users,
		sessions:   sessions,
		authConfig: authConfig,
		sms:        sms,
		email:      email,
		publisher:  publisher,
		issuer:     issuer,
		tokenCfg:   tokenCfg,
		cache:      cache,
		locker:     locker,
		rateGuard:  rateGuard,
	}
}

// Register 校验当前产品注册开关与账号密码参数，在目标产品子库创建用户并发布 product.user.registered 异步事件。
func (u *UserUsecase) Register(ctx context.Context, target model.ProductTarget, input model.UserRegisterInput, requestID string) (model.User, error) {
	if u.authConfig != nil {
		setting, err := u.authConfig.GetSetting(ctx, target.ID)
		if err != nil {
			return model.User{}, err
		}
		if !setting.PasswordRegisterEnabled {
			return model.User{}, model.NewError(model.ErrorForbidden, "REGISTER_DISABLED", "当前产品暂未开放账号密码注册")
		}
	}
	username, msg := sharedmodel.ValidateUsername(input.Username)
	if msg != "" {
		return model.User{}, model.NewError(model.ErrorInvalid, "INVALID_USER", msg)
	}
	if msg := sharedmodel.ValidatePassword(input.Password); msg != "" {
		return model.User{}, model.NewError(model.ErrorInvalid, "INVALID_USER", msg)
	}
	nickname := strings.TrimSpace(input.Nickname)
	if nickname == "" {
		nickname = username
	} else {
		var nickErr string
		nickname, nickErr = sharedmodel.ValidateNickname(nickname)
		if nickErr != "" {
			return model.User{}, model.NewError(model.ErrorInvalid, "INVALID_USER", nickErr)
		}
	}
	var created model.User
	err := u.withRegisterLock(ctx, target.ID, username, func(lockCtx context.Context) error {
		hash, hashErr := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
		if hashErr != nil {
			return model.WrapError(model.ErrorInternal, "PASSWORD_HASH_FAILED", "服务暂时不可用", hashErr)
		}
		saved, createErr := u.users.Create(lockCtx, target.ID, username, nickname, string(hash))
		if createErr != nil {
			return createErr
		}
		created = saved
		return nil
	})
	if err != nil {
		return model.User{}, err
	}
	u.publishUserRegistered(ctx, target, created, requestID)
	return created, nil
}

// Get 按整数产品 ID 与用户 ID 查询用户公开信息，优先走 Redis 5 分钟缓存并防穿透。
func (u *UserUsecase) Get(ctx context.Context, target model.ProductTarget, userID int) (model.User, error) {
	if userID <= 0 {
		return model.User{}, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	user, found, err := redisx.GetOrLoad(ctx, u.cache, rediskeys.ProductUser(target.ID, userID), redisx.CacheOptions{
		TTL:     5 * time.Minute,
		NullTTL: 10 * time.Second,
	}, func(loadCtx context.Context) (model.User, bool, error) {
		loaded, getErr := u.users.GetByID(loadCtx, target.ID, userID)
		if getErr != nil {
			if typed, ok := model.AsError(getErr); ok && typed.Kind == model.ErrorNotFound {
				return model.User{}, false, nil
			}
			return model.User{}, false, getErr
		}
		return loaded, true, nil
	})
	if err != nil {
		return model.User{}, err
	}
	if !found {
		return model.User{}, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	return user, nil
}

// withRegisterLock 按产品 ID 与用户名加短时分布式锁，拦截瞬间高并发重复注册洪峰。
func (u *UserUsecase) withRegisterLock(ctx context.Context, productID int, username string, fn func(context.Context) error) error {
	if u.locker == nil {
		return fn(ctx)
	}
	err := u.locker.WithLock(ctx, rediskeys.LockUserRegister(productID, username), redisx.LockOptions{
		TTL: 5 * time.Second,
	}, fn)
	if errors.Is(err, redisx.ErrLockNotAcquired) {
		return model.NewError(model.ErrorConflict, "REGISTER_IN_PROGRESS", "相同用户名正在注册处理中，请稍后重试")
	}
	return err
}

// publishUserRegistered 在用户注册落盘后直连发布 product.user.registered，失败时由 Publisher 自动写主库 Outbox。
func (u *UserUsecase) publishUserRegistered(ctx context.Context, target model.ProductTarget, created model.User, requestID string) {
	if u.publisher == nil {
		return
	}
	payload, err := json.Marshal(messaging.ProductUserRegisteredPayload{
		UserID:   created.ID,
		Username: created.Username,
	})
	if err != nil {
		return
	}
	event := messaging.Event{
		ID:            uuid.NewString(),
		Type:          messaging.EventProductUserRegistered,
		Version:       1,
		OccurredAt:    time.Now(),
		CorrelationID: requestID,
		ProductID:     target.ID,
		Payload:       payload,
	}
	_ = u.publisher.Publish(ctx, event, target.QueueMode, target.Key)
}

// invalidateUserProfileCache 失效指定用户的公开资料 Redis 缓存。
func (u *UserUsecase) invalidateUserProfileCache(ctx context.Context, productID, userID int) {
	if u.cache != nil {
		_ = u.cache.Delete(ctx, rediskeys.ProductUser(productID, userID))
	}
}

// invalidateAuthStateCache 失效指定用户的在线会话与状态鉴权缓存。
func (u *UserUsecase) invalidateAuthStateCache(ctx context.Context, productID, userID int) {
	if u.cache != nil {
		_ = u.cache.Delete(ctx, rediskeys.ProductUserAuthState(productID, userID))
	}
}

// invalidateUserPointsSummaryCache 失效指定用户的实时积分汇总 Redis 缓存，防止自助注销后短期读到旧余额。
func (u *UserUsecase) invalidateUserPointsSummaryCache(ctx context.Context, productID, userID int) {
	if u.cache != nil {
		_ = u.cache.Delete(ctx, rediskeys.UserPointsSummary(productID, userID))
	}
}
