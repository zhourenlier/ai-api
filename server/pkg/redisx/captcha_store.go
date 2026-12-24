package redisx

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	rediskeys "project.com/pkg/redisx/keys"
)

// SlideChallengePoint 表示存储在 Redis 中的滑动拼图目标核验坐标。
type SlideChallengePoint struct {
	X int
	Y int
}

var captchaGetAndDelScript = redis.NewScript(`
local val = redis.call("GET", KEYS[1])
if not val then
	return ""
end
redis.call("DEL", KEYS[1])
return val
`)

// CaptchaStore 封装基于 Redis 原子脚本的滑动拼图挑战坐标与一次性核验票据存储。
type CaptchaStore struct {
	client *Client
}

// NewCaptchaStore 基于统一 Redis Client 创建滑动拼图验证码原子存储器。
func NewCaptchaStore(client *Client) *CaptchaStore {
	return &CaptchaStore{client: client}
}

// SaveChallenge 将滑动拼图的目标坐标按产品与设备绑定写入 Redis，供单次核验消费。
func (s *CaptchaStore) SaveChallenge(ctx context.Context, productID int, deviceCode, captchaID string, point SlideChallengePoint, ttl time.Duration) error {
	if s == nil || !s.client.Enabled() {
		return ErrRedisUnavailable
	}
	key := s.client.Key(rediskeys.CaptchaChallenge(productID, deviceCode, captchaID))
	val := fmt.Sprintf("%d:%d", point.X, point.Y)
	if err := s.client.rdb.Set(ctx, key, val, ttl).Err(); err != nil {
		return fmt.Errorf("%w: %v", ErrRedisUnavailable, err)
	}
	return nil
}

// ConsumeChallenge 原子读取并立即销毁滑动拼图挑战坐标，保证每个拼图仅可核验一次（防暴力试探）。
func (s *CaptchaStore) ConsumeChallenge(ctx context.Context, productID int, deviceCode, captchaID string) (SlideChallengePoint, bool, error) {
	if s == nil || !s.client.Enabled() {
		return SlideChallengePoint{}, false, ErrRedisUnavailable
	}
	key := s.client.Key(rediskeys.CaptchaChallenge(productID, deviceCode, captchaID))
	raw, err := captchaGetAndDelScript.Run(ctx, s.client.rdb, []string{key}).Text()
	if err != nil {
		return SlideChallengePoint{}, false, fmt.Errorf("%w: %v", ErrRedisUnavailable, err)
	}
	if raw == "" {
		return SlideChallengePoint{}, false, nil
	}
	parts := strings.Split(raw, ":")
	if len(parts) != 2 {
		return SlideChallengePoint{}, false, nil
	}
	x, errX := strconv.Atoi(parts[0])
	y, errY := strconv.Atoi(parts[1])
	if errX != nil || errY != nil {
		return SlideChallengePoint{}, false, nil
	}
	return SlideChallengePoint{X: x, Y: y}, true, nil
}

// SaveTicket 将滑动拼图核验通过后签发的一次性票据按产品与设备绑定写入 Redis。
func (s *CaptchaStore) SaveTicket(ctx context.Context, productID int, deviceCode, ticket string, ttl time.Duration) error {
	if s == nil || !s.client.Enabled() {
		return ErrRedisUnavailable
	}
	key := s.client.Key(rediskeys.CaptchaTicket(productID, deviceCode, ticket))
	if err := s.client.rdb.Set(ctx, key, "1", ttl).Err(); err != nil {
		return fmt.Errorf("%w: %v", ErrRedisUnavailable, err)
	}
	return nil
}

// ConsumeTicket 原子校验并立即销毁一次性拼图票据，确保同一票据仅可放行一次短信发送请求。
func (s *CaptchaStore) ConsumeTicket(ctx context.Context, productID int, deviceCode, ticket string) (bool, error) {
	if s == nil || !s.client.Enabled() {
		return false, ErrRedisUnavailable
	}
	key := s.client.Key(rediskeys.CaptchaTicket(productID, deviceCode, ticket))
	raw, err := captchaGetAndDelScript.Run(ctx, s.client.rdb, []string{key}).Text()
	if err != nil {
		return false, fmt.Errorf("%w: %v", ErrRedisUnavailable, err)
	}
	return raw == "1", nil
}
