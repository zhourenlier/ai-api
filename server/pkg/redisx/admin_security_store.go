package redisx

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	rediskeys "project.com/pkg/redisx/keys"
)

// consumeGetDelLua 以 Redis 5.x 兼容的 GET+DEL 原子消费一次性票据（禁用 GETDEL）。
const consumeGetDelLua = `
local val = redis.call('GET', KEYS[1])
if val then
  redis.call('DEL', KEYS[1])
end
return val
`

// AdminSecurityStore 封装管理端登录失败锁定、TOTP 临时绑定密钥、两步登录票据与防重放的 Redis 原子操作。
type AdminSecurityStore struct {
	client *Client
}

// NewAdminSecurityStore 创建管理端账号安全 Redis 存储。
func NewAdminSecurityStore(client *Client) *AdminSecurityStore {
	return &AdminSecurityStore{client: client}
}

// IsLoginLocked 检查指定管理员是否处于连续失败锁定态，返回是否锁定及剩余锁定秒数；Redis 异常降级放行。
func (s *AdminSecurityStore) IsLoginLocked(ctx context.Context, username string) (bool, int) {
	if s == nil || !s.client.Enabled() || strings.TrimSpace(username) == "" {
		return false, 0
	}
	ttl, err := s.client.rdb.TTL(ctx, s.client.Key(rediskeys.AdminLoginLock(username))).Result()
	if err != nil || ttl <= 0 {
		return false, 0
	}
	sec := int(ttl.Seconds())
	if sec < 1 {
		sec = 1
	}
	return true, sec
}

// RecordLoginFailure 累加管理员登录失败次数，达到阈值时写入锁定键并返回是否触发锁定。
func (s *AdminSecurityStore) RecordLoginFailure(ctx context.Context, username string, maxFailures int, window, lockDuration time.Duration) (bool, int) {
	if s == nil || !s.client.Enabled() || strings.TrimSpace(username) == "" || maxFailures <= 0 {
		return false, 0
	}
	failKey := s.client.Key(rediskeys.AdminLoginFail(username))
	count, err := s.client.rdb.Incr(ctx, failKey).Result()
	if err != nil {
		return false, 0
	}
	if count == 1 {
		_ = s.client.rdb.PExpire(ctx, failKey, window).Err()
	}
	if int(count) >= maxFailures {
		lockKey := s.client.Key(rediskeys.AdminLoginLock(username))
		_ = s.client.rdb.Set(ctx, lockKey, "1", lockDuration).Err()
		_ = s.client.rdb.Del(ctx, failKey).Err()
		return true, int(count)
	}
	return false, int(count)
}

// ClearLoginFailures 清空管理员的登录失败计数与锁定状态（用于登录成功或超管手动解锁）。
func (s *AdminSecurityStore) ClearLoginFailures(ctx context.Context, username string) {
	if s == nil || !s.client.Enabled() || strings.TrimSpace(username) == "" {
		return
	}
	_ = s.client.rdb.Del(ctx,
		s.client.Key(rediskeys.AdminLoginFail(username)),
		s.client.Key(rediskeys.AdminLoginLock(username)),
	).Err()
}

// SavePendingTOTP 将待用户扫码确认的加密 TOTP 密钥临时写入 Redis（默认 10 分钟过期）。
func (s *AdminSecurityStore) SavePendingTOTP(ctx context.Context, adminID int, secretEnc string, ttl time.Duration) error {
	if s == nil || !s.client.Enabled() {
		return ErrRedisUnavailable
	}
	return s.client.rdb.Set(ctx, s.client.Key(rediskeys.AdminTOTPPending(adminID)), secretEnc, ttl).Err()
}

// GetPendingTOTP 读取管理员尚未确认绑定的临时 TOTP 密文。
func (s *AdminSecurityStore) GetPendingTOTP(ctx context.Context, adminID int) (string, bool, error) {
	if s == nil || !s.client.Enabled() {
		return "", false, ErrRedisUnavailable
	}
	val, err := s.client.rdb.Get(ctx, s.client.Key(rediskeys.AdminTOTPPending(adminID))).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return val, true, nil
}

// DeletePendingTOTP 删除已完成绑定或作废的临时 TOTP 密文。
func (s *AdminSecurityStore) DeletePendingTOTP(ctx context.Context, adminID int) {
	if s == nil || !s.client.Enabled() {
		return
	}
	_ = s.client.rdb.Del(ctx, s.client.Key(rediskeys.AdminTOTPPending(adminID))).Err()
}

// SaveTOTPChallenge 保存两步登录临时 Challenge 票据与管理员 ID 映射。
func (s *AdminSecurityStore) SaveTOTPChallenge(ctx context.Context, token string, adminID int, ttl time.Duration) error {
	if s == nil || !s.client.Enabled() {
		return ErrRedisUnavailable
	}
	return s.client.rdb.Set(ctx, s.client.Key(rediskeys.AdminTOTPChallenge(token)), strconv.Itoa(adminID), ttl).Err()
}

// ConsumeTOTPChallenge 原子读取并销毁两步登录 Challenge 票据，防止重放。
func (s *AdminSecurityStore) ConsumeTOTPChallenge(ctx context.Context, token string) (int, bool, error) {
	if s == nil || !s.client.Enabled() {
		return 0, false, ErrRedisUnavailable
	}
	raw, err := s.client.rdb.Eval(ctx, consumeGetDelLua, []string{s.client.Key(rediskeys.AdminTOTPChallenge(token))}).Result()
	if errors.Is(err, redis.Nil) || raw == nil {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	str, _ := raw.(string)
	adminID, convErr := strconv.Atoi(str)
	if convErr != nil || adminID <= 0 {
		return 0, false, nil
	}
	return adminID, true, nil
}

// MarkTOTPStepUsed 以 SET NX PX 标记指定步长的 TOTP 验证码已被消费；已使用返回 false 防重放，Redis 不可用时降级放行。
func (s *AdminSecurityStore) MarkTOTPStepUsed(ctx context.Context, adminID int, step int64, ttl time.Duration) bool {
	if s == nil || !s.client.Enabled() {
		return true
	}
	ok, err := s.client.rdb.SetNX(ctx, s.client.Key(rediskeys.AdminTOTPUsedStep(adminID, step)), "1", ttl).Result()
	if err != nil {
		return true
	}
	return ok
}
