package biz

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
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

// UserTokenIssuer 定义客户端用户 JWT 签发窄接口，解耦业务层与具体认证实现。
type UserTokenIssuer interface {
	IssueUser(userID, productID int, deviceCode string) (string, error)
}

// UserUsecase 负责单个产品子库中的 C 端用户注册（含分布式锁防重）、登录鉴权与公开信息高频查询（含 Redis 缓存）。
type UserUsecase struct {
	users     repository.UserRepository
	publisher UserEventPublisher
	issuer    UserTokenIssuer
	cache     *redisx.Cache
	locker    *redisx.Locker
}

// NewUserUsecase 创建带 Redis 缓存、注册分布式锁与令牌签发能力的用户端用户业务用例。
func NewUserUsecase(users repository.UserRepository, publisher UserEventPublisher, issuer UserTokenIssuer, cache *redisx.Cache, locker *redisx.Locker) *UserUsecase {
	return &UserUsecase{users: users, publisher: publisher, issuer: issuer, cache: cache, locker: locker}
}

// Register 校验注册参数并在目标产品子库创建用户；提交后发布 product.user.registered 异步事件。
func (u *UserUsecase) Register(ctx context.Context, target model.ProductTarget, input model.UserRegisterInput, requestID string) (model.User, error) {
	username := strings.TrimSpace(input.Username)
	nickname := strings.TrimSpace(input.Nickname)
	if len(username) < 3 || len(username) > 64 {
		return model.User{}, model.NewError(model.ErrorInvalid, "INVALID_USER", "用户名长度需为 3~64 字符")
	}
	if len(input.Password) < 8 || len(input.Password) > 128 {
		return model.User{}, model.NewError(model.ErrorInvalid, "INVALID_USER", "密码长度需为 8~128 字符")
	}
	if nickname == "" || len(nickname) > 64 {
		return model.User{}, model.NewError(model.ErrorInvalid, "INVALID_USER", "昵称不能为空且不超过 64 字符")
	}
	var phone *string
	if input.Phone != nil {
		cleaned := strings.TrimSpace(*input.Phone)
		if cleaned != "" {
			if len(cleaned) > 32 {
				return model.User{}, model.NewError(model.ErrorInvalid, "INVALID_USER", "手机号长度不能超过 32 字符")
			}
			phone = &cleaned
		}
	}
	var created model.User
	err := u.withRegisterLock(ctx, target.ID, username, func(lockCtx context.Context) error {
		hash, hashErr := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
		if hashErr != nil {
			return model.WrapError(model.ErrorInternal, "PASSWORD_HASH_FAILED", "服务暂时不可用", hashErr)
		}
		saved, createErr := u.users.Create(lockCtx, target.ID, username, nickname, phone, string(hash))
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

// Login 校验客户端用户名密码与账号状态，签发绑定当前产品与设备码的访问令牌。
func (u *UserUsecase) Login(ctx context.Context, target model.ProductTarget, input model.UserLoginInput) (model.UserLoginResult, error) {
	username := strings.TrimSpace(input.Username)
	deviceCode := strings.TrimSpace(input.DeviceCode)
	if username == "" || input.Password == "" {
		return model.UserLoginResult{}, model.NewError(model.ErrorInvalid, "INVALID_CREDENTIALS", "用户名和密码不能为空")
	}
	if deviceCode == "" {
		return model.UserLoginResult{}, model.NewError(model.ErrorInvalid, "DEVICE_CODE_REQUIRED", "请求头缺少设备标识 X-Device-Code")
	}
	if u.issuer == nil {
		return model.UserLoginResult{}, model.NewError(model.ErrorInternal, "AUTH_UNAVAILABLE", "登录服务暂不可用")
	}
	record, err := u.users.GetAuthByUsername(ctx, target.ID, username)
	if err != nil {
		if typed, ok := model.AsError(err); ok && typed.Kind == model.ErrorNotFound {
			return model.UserLoginResult{}, model.NewError(model.ErrorUnauthorized, "INVALID_CREDENTIALS", "用户名或密码错误")
		}
		return model.UserLoginResult{}, err
	}
	if record.User.Status != model.UserStatusEnabled {
		return model.UserLoginResult{}, model.NewError(model.ErrorForbidden, "USER_DISABLED", "该账号已被停用")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(record.PasswordHash), []byte(input.Password)); err != nil {
		return model.UserLoginResult{}, model.NewError(model.ErrorUnauthorized, "INVALID_CREDENTIALS", "用户名或密码错误")
	}
	token, err := u.issuer.IssueUser(record.User.ID, target.ID, deviceCode)
	if err != nil {
		return model.UserLoginResult{}, model.WrapError(model.ErrorInternal, "TOKEN_ISSUE_FAILED", "登录凭证签发失败", err)
	}
	return model.UserLoginResult{Token: token, User: record.User}, nil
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
