package redisx

import (
	"context"
	"fmt"
	"strconv"
	"time"

	rediskeys "project.com/pkg/redisx/keys"
)

// EmailPrepareInput 封装原子邮件发送前置校验与写码所需的全部参数。
type EmailPrepareInput struct {
	ProductID      int
	Scene          string
	Email          string
	IdempotencyKey string
	MessageID      string
	Code           string
	CodeTTL        time.Duration
	Cooldown       time.Duration
	DailyLimit     int
	DailyDate      string
}

// EmailRollbackInput 封装发布与 Outbox 双失败时回滚邮件冷却锁与验证码所需的参数。
type EmailRollbackInput struct {
	ProductID      int
	Scene          string
	Email          string
	IdempotencyKey string
	MessageID      string
	DailyDate      string
}

// EmailStore 复用包内兼容 Redis 5.x+ 的原子 Lua 脚本，提供邮件发送幂等、冷却限流与一次性验证码核验能力。
type EmailStore struct {
	client *Client
}

// NewEmailStore 基于统一 Redis Client 创建邮箱验证码与防刷原子存储器。
func NewEmailStore(client *Client) *EmailStore {
	return &EmailStore{client: client}
}

// PrepareSend 原子执行幂等键命中检查、60s 冷却校验、自然日配额校验与验证码落盘。
func (s *EmailStore) PrepareSend(ctx context.Context, input EmailPrepareInput) (SMSPrepareResult, error) {
	if s == nil || !s.client.Enabled() {
		return SMSPrepareResult{}, ErrRedisUnavailable
	}
	codeKey := s.client.Key(rediskeys.EmailCode(input.ProductID, input.Scene, input.Email))
	cooldownKey := s.client.Key(rediskeys.EmailCooldown(input.ProductID, input.Scene, input.Email))
	dailyKey := s.client.Key(rediskeys.EmailDailyCount(input.ProductID, input.Email, input.DailyDate))
	idemKey := cooldownKey
	hasIdem := "0"
	if input.IdempotencyKey != "" {
		hasIdem = "1"
		idemKey = s.client.Key(rediskeys.EmailIdempotency(input.ProductID, input.Scene, input.Email, input.IdempotencyKey))
	}
	codeSec := durationSeconds(input.CodeTTL, 600)
	coolSec := durationSeconds(input.Cooldown, 60)
	raw, err := smsPrepareSendScript.Run(ctx, s.client.rdb,
		[]string{codeKey, cooldownKey, dailyKey, idemKey},
		hasIdem,
		input.MessageID,
		fmt.Sprintf("%s:0", input.Code),
		codeSec,
		coolSec,
		input.DailyLimit,
		90000,
	).StringSlice()
	if err != nil {
		return SMSPrepareResult{}, fmt.Errorf("%w: %v", ErrRedisUnavailable, err)
	}
	if len(raw) < 3 {
		return SMSPrepareResult{}, fmt.Errorf("unexpected email prepare script result")
	}
	ttlSec, _ := strconv.Atoi(raw[2])
	return SMSPrepareResult{
		Status:          SMSPrepareStatus(raw[0]),
		MessageID:       raw[1],
		CooldownSeconds: ttlSec,
	}, nil
}

// RollbackSend 在消息投递与主库 Outbox 双重失败时按 messageID 归属回滚邮件冷却锁、验证码与日计数。
func (s *EmailStore) RollbackSend(ctx context.Context, input EmailRollbackInput) error {
	if s == nil || !s.client.Enabled() {
		return nil
	}
	codeKey := s.client.Key(rediskeys.EmailCode(input.ProductID, input.Scene, input.Email))
	cooldownKey := s.client.Key(rediskeys.EmailCooldown(input.ProductID, input.Scene, input.Email))
	dailyKey := s.client.Key(rediskeys.EmailDailyCount(input.ProductID, input.Email, input.DailyDate))
	idemKey := cooldownKey
	hasIdem := "0"
	if input.IdempotencyKey != "" {
		hasIdem = "1"
		idemKey = s.client.Key(rediskeys.EmailIdempotency(input.ProductID, input.Scene, input.Email, input.IdempotencyKey))
	}
	return smsRollbackSendScript.Run(ctx, s.client.rdb,
		[]string{codeKey, cooldownKey, dailyKey, idemKey},
		hasIdem,
		input.MessageID,
	).Err()
}

// VerifyAndConsume 原子比对邮箱验证码；匹配立即销毁防重放，错误递增计数达上限立即销毁防穷举。
func (s *EmailStore) VerifyAndConsume(ctx context.Context, productID int, scene, email, code string, maxAttempts int) (SMSVerifyStatus, error) {
	if s == nil || !s.client.Enabled() {
		return "", ErrRedisUnavailable
	}
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	codeKey := s.client.Key(rediskeys.EmailCode(productID, scene, email))
	res, err := smsVerifyConsumeScript.Run(ctx, s.client.rdb, []string{codeKey}, code, maxAttempts).Text()
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrRedisUnavailable, err)
	}
	return SMSVerifyStatus(res), nil
}
