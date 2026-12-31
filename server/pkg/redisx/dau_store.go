package redisx

import (
	"context"
	"strconv"
	"strings"
	"time"

	rediskeys "project.com/pkg/redisx/keys"
)

const dauKeyTTL = 72 * time.Hour

// DAUStore 基于 Redis 5.x 原生 HyperLogLog（PFADD / PFCOUNT）提供低内存占用的产品日活去重计数能力。
type DAUStore struct {
	client *Client
}

// NewDAUStore 创建产品日活 HyperLogLog 存储。
func NewDAUStore(client *Client) *DAUStore {
	return &DAUStore{client: client}
}

// RecordActiveUser 记录指定产品在某自然日的活跃用户 ID；Redis 不可用时静默忽略，绝不阻塞主请求。
func (s *DAUStore) RecordActiveUser(ctx context.Context, productID int, statDate string, userID int) {
	if s == nil || !s.client.Enabled() || productID <= 0 || userID <= 0 || strings.TrimSpace(statDate) == "" {
		return
	}
	key := s.client.Key(rediskeys.ProductDAU(productID, statDate))
	added, err := s.client.rdb.PFAdd(ctx, key, strconv.Itoa(userID)).Result()
	if err != nil {
		return
	}
	if added > 0 {
		_ = s.client.rdb.Expire(ctx, key, dauKeyTTL).Err()
	}
}

// CountDAU 返回指定产品在某自然日的 HyperLogLog 近似去重日活数；Redis 不可用时返回 0 供数据库兜底。
func (s *DAUStore) CountDAU(ctx context.Context, productID int, statDate string) int64 {
	if s == nil || !s.client.Enabled() || productID <= 0 || strings.TrimSpace(statDate) == "" {
		return 0
	}
	key := s.client.Key(rediskeys.ProductDAU(productID, statDate))
	count, err := s.client.rdb.PFCount(ctx, key).Result()
	if err != nil || count < 0 {
		return 0
	}
	return count
}
