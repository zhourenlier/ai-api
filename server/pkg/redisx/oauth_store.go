package redisx

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	rediskeys "project.com/pkg/redisx/keys"
)

// OAuthStatePayload 表示存入 Redis 一次性 state 票据中的授权上下文载荷。
type OAuthStatePayload struct {
	ProductID  int    `json:"productId"`
	Provider   int    `json:"provider"`
	AppType    int    `json:"appType"`
	OAuthAppID int    `json:"oauthAppId"`
	Scene      string `json:"scene"`
	UserID     int    `json:"userId,omitempty"`
	DeviceCode string `json:"deviceCode,omitempty"`
	Scope      string `json:"scope,omitempty"`
}

var oauthStateGetAndDelScript = redis.NewScript(`
local val = redis.call("GET", KEYS[1])
if not val then
	return ""
end
redis.call("DEL", KEYS[1])
return val
`)

// OAuthStore 封装基于 Redis 的第三方授权一次性 state 原子存储与小程序 session_key 短期密文缓存。
type OAuthStore struct {
	client *Client
}

// NewOAuthStore 基于统一 Redis Client 创建第三方登录状态存储器。
func NewOAuthStore(client *Client) *OAuthStore {
	return &OAuthStore{client: client}
}

// SaveState 将授权上下文按 state 写入 Redis 并设置有效期，防止 CSRF 与回调重放。
func (s *OAuthStore) SaveState(ctx context.Context, state string, payload OAuthStatePayload, ttl time.Duration) error {
	if s == nil || !s.client.Enabled() {
		return ErrRedisUnavailable
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal oauth state payload: %w", err)
	}
	key := s.client.Key(rediskeys.OAuthState(state))
	if err := s.client.rdb.Set(ctx, key, string(raw), ttl).Err(); err != nil {
		return fmt.Errorf("%w: %v", ErrRedisUnavailable, err)
	}
	return nil
}

// ConsumeState 使用 Lua GET+DEL 原子读取并立即销毁 state 票据，兼容 Redis 5.x/6.x/7.x。
func (s *OAuthStore) ConsumeState(ctx context.Context, state string) (OAuthStatePayload, bool, error) {
	if s == nil || !s.client.Enabled() {
		return OAuthStatePayload{}, false, ErrRedisUnavailable
	}
	key := s.client.Key(rediskeys.OAuthState(state))
	raw, err := oauthStateGetAndDelScript.Run(ctx, s.client.rdb, []string{key}).Text()
	if err != nil {
		return OAuthStatePayload{}, false, fmt.Errorf("%w: %v", ErrRedisUnavailable, err)
	}
	if raw == "" {
		return OAuthStatePayload{}, false, nil
	}
	var payload OAuthStatePayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return OAuthStatePayload{}, false, nil
	}
	return payload, true, nil
}

// SaveMiniSession 将加密后的小程序 session_key 写入后端 Redis 短期缓存（绝不下发前端）。
func (s *OAuthStore) SaveMiniSession(ctx context.Context, productID, userID, oauthAppID int, cipherText string, ttl time.Duration) error {
	if s == nil || !s.client.Enabled() || cipherText == "" {
		return nil
	}
	key := s.client.Key(rediskeys.OAuthMiniSession(productID, userID, oauthAppID))
	return s.client.rdb.Set(ctx, key, cipherText, ttl).Err()
}
