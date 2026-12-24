package redisx

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	rediskeys "project.com/pkg/redisx/keys"
)

// ErrRedisUnavailable 表示 Redis 未配置或当前不可达，验证码等强一致安全流程不可降级放行。
var ErrRedisUnavailable = errors.New("redis unavailable")

// SMSPrepareStatus 描述统一短信发送前原子幂等与防刷检查的状态结果。
type SMSPrepareStatus string

const (
	// SMSPrepareOK 表示校验通过且已原子写入新验证码、冷却锁与自然日计数。
	SMSPrepareOK SMSPrepareStatus = "OK"
	// SMSPrepareIdempotentHit 表示命中相同幂等键，直接复用原 messageId 而不重复发短信。
	SMSPrepareIdempotentHit SMSPrepareStatus = "IDEM_HIT"
	// SMSPrepareCooldownActive 表示处于重发冷却期内，拒绝重复入队。
	SMSPrepareCooldownActive SMSPrepareStatus = "COOLDOWN"
	// SMSPrepareDailyLimit 表示超出单产品单手机号自然日发送上限。
	SMSPrepareDailyLimit SMSPrepareStatus = "DAILY_LIMIT"
)

// SMSVerifyStatus 描述短信验证码原子核验与一次性消费的结果状态。
type SMSVerifyStatus string

const (
	// SMSVerifyOK 表示验证码匹配且已原子销毁。
	SMSVerifyOK SMSVerifyStatus = "OK"
	// SMSVerifyExpired 表示验证码不存在或已过期。
	SMSVerifyExpired SMSVerifyStatus = "EXPIRED"
	// SMSVerifyInvalid 表示验证码不匹配，已递增错误次数但尚未达到销毁上限。
	SMSVerifyInvalid SMSVerifyStatus = "INVALID"
	// SMSVerifyTooManyAttempts 表示连续输错达到上限，验证码已被立即销毁。
	SMSVerifyTooManyAttempts SMSVerifyStatus = "TOO_MANY_ATTEMPTS"
)

// SMSPrepareInput 封装原子短信发送前置校验与写码所需的全部参数。
type SMSPrepareInput struct {
	ProductID      int
	Scene          string
	Phone          string
	IdempotencyKey string
	MessageID      string
	Code           string
	CodeTTL        time.Duration
	Cooldown       time.Duration
	DailyLimit     int
	DailyDate      string
}

// SMSPrepareResult 描述原子短信发送前置检查与写码的执行结果。
type SMSPrepareResult struct {
	Status          SMSPrepareStatus
	MessageID       string
	CooldownSeconds int
}

// SMSRollbackInput 封装发布与 Outbox 双失败时回滚短信冷却锁与验证码所需的参数。
type SMSRollbackInput struct {
	ProductID      int
	Scene          string
	Phone          string
	IdempotencyKey string
	MessageID      string
	DailyDate      string
}

var smsPrepareSendScript = redis.NewScript(`
local hasIdem = ARGV[1]
if hasIdem == "1" then
	local existing = redis.call("GET", KEYS[4])
	if existing then
		local ttl = redis.call("TTL", KEYS[2])
		if ttl < 1 then
			ttl = 1
		end
		return {"IDEM_HIT", existing, tostring(ttl)}
	end
end
local coolTTL = redis.call("TTL", KEYS[2])
if coolTTL > 0 then
	return {"COOLDOWN", "", tostring(coolTTL)}
end
local daily = tonumber(redis.call("GET", KEYS[3]) or "0")
if daily >= tonumber(ARGV[6]) then
	return {"DAILY_LIMIT", "", "0"}
end
redis.call("SET", KEYS[1], ARGV[3], "EX", tonumber(ARGV[4]))
redis.call("SET", KEYS[2], ARGV[2], "EX", tonumber(ARGV[5]))
if hasIdem == "1" then
	redis.call("SET", KEYS[4], ARGV[2], "EX", tonumber(ARGV[5]))
end
local nextDaily = redis.call("INCR", KEYS[3])
if nextDaily == 1 then
	redis.call("EXPIRE", KEYS[3], tonumber(ARGV[7]))
end
return {"OK", ARGV[2], ARGV[5]}
`)

var smsRollbackSendScript = redis.NewScript(`
if redis.call("GET", KEYS[2]) ~= ARGV[2] then
	return 0
end
redis.call("DEL", KEYS[1], KEYS[2])
if ARGV[1] == "1" then
	redis.call("DEL", KEYS[4])
end
local daily = tonumber(redis.call("GET", KEYS[3]) or "0")
if daily > 1 then
	redis.call("DECR", KEYS[3])
elseif daily == 1 then
	redis.call("DEL", KEYS[3])
end
return 1
`)

var smsVerifyConsumeScript = redis.NewScript(`
local raw = redis.call("GET", KEYS[1])
if not raw then
	return "EXPIRED"
end
local sep = string.find(raw, ":", 1, true)
if not sep then
	redis.call("DEL", KEYS[1])
	return "EXPIRED"
end
local storedCode = string.sub(raw, 1, sep - 1)
local attempts = tonumber(string.sub(raw, sep + 1)) or 0
if storedCode == ARGV[1] then
	redis.call("DEL", KEYS[1])
	return "OK"
end
attempts = attempts + 1
if attempts >= tonumber(ARGV[2]) then
	redis.call("DEL", KEYS[1])
	return "TOO_MANY_ATTEMPTS"
end
local pttl = redis.call("PTTL", KEYS[1])
if pttl > 0 then
	redis.call("SET", KEYS[1], storedCode .. ":" .. tostring(attempts), "PX", pttl)
else
	redis.call("DEL", KEYS[1])
	return "EXPIRED"
end
return "INVALID"
`)

// SMSStore 封装基于 Redis Lua 原子脚本的短信发送幂等、冷却限流、验证码存储与一次性核验能力。
type SMSStore struct {
	client *Client
}

// NewSMSStore 基于统一 Redis Client 创建短信验证码与防刷原子存储器。
func NewSMSStore(client *Client) *SMSStore {
	return &SMSStore{client: client}
}

// PrepareSend 原子执行幂等键命中检查、60s 冷却校验、自然日配额校验与验证码落盘。
func (s *SMSStore) PrepareSend(ctx context.Context, input SMSPrepareInput) (SMSPrepareResult, error) {
	if s == nil || !s.client.Enabled() {
		return SMSPrepareResult{}, ErrRedisUnavailable
	}
	codeKey := s.client.Key(rediskeys.SMSCode(input.ProductID, input.Scene, input.Phone))
	cooldownKey := s.client.Key(rediskeys.SMSCooldown(input.ProductID, input.Scene, input.Phone))
	dailyKey := s.client.Key(rediskeys.SMSDailyCount(input.ProductID, input.Phone, input.DailyDate))
	idemKey := cooldownKey
	hasIdem := "0"
	if input.IdempotencyKey != "" {
		hasIdem = "1"
		idemKey = s.client.Key(rediskeys.SMSIdempotency(input.ProductID, input.Scene, input.Phone, input.IdempotencyKey))
	}
	codeSec := durationSeconds(input.CodeTTL, 300)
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
		return SMSPrepareResult{}, fmt.Errorf("unexpected sms prepare script result")
	}
	ttlSec, _ := strconv.Atoi(raw[2])
	return SMSPrepareResult{
		Status:          SMSPrepareStatus(raw[0]),
		MessageID:       raw[1],
		CooldownSeconds: ttlSec,
	}, nil
}

// RollbackSend 在消息投递与主库 Outbox 双重失败时按 messageID 归属回滚冷却锁、验证码与日计数。
func (s *SMSStore) RollbackSend(ctx context.Context, input SMSRollbackInput) error {
	if s == nil || !s.client.Enabled() {
		return nil
	}
	codeKey := s.client.Key(rediskeys.SMSCode(input.ProductID, input.Scene, input.Phone))
	cooldownKey := s.client.Key(rediskeys.SMSCooldown(input.ProductID, input.Scene, input.Phone))
	dailyKey := s.client.Key(rediskeys.SMSDailyCount(input.ProductID, input.Phone, input.DailyDate))
	idemKey := cooldownKey
	hasIdem := "0"
	if input.IdempotencyKey != "" {
		hasIdem = "1"
		idemKey = s.client.Key(rediskeys.SMSIdempotency(input.ProductID, input.Scene, input.Phone, input.IdempotencyKey))
	}
	return smsRollbackSendScript.Run(ctx, s.client.rdb,
		[]string{codeKey, cooldownKey, dailyKey, idemKey},
		hasIdem,
		input.MessageID,
	).Err()
}

// VerifyAndConsume 原子比对短信验证码；匹配立即销毁防重放，错误递增计数达上限立即销毁防穷举。
func (s *SMSStore) VerifyAndConsume(ctx context.Context, productID int, scene, phone, code string, maxAttempts int) (SMSVerifyStatus, error) {
	if s == nil || !s.client.Enabled() {
		return "", ErrRedisUnavailable
	}
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	codeKey := s.client.Key(rediskeys.SMSCode(productID, scene, phone))
	res, err := smsVerifyConsumeScript.Run(ctx, s.client.rdb, []string{codeKey}, code, maxAttempts).Text()
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrRedisUnavailable, err)
	}
	return SMSVerifyStatus(res), nil
}

// durationSeconds 将时长向上规整为正整数秒，非正值时返回指定默认值。
func durationSeconds(d time.Duration, fallback int) int {
	if d <= 0 {
		return fallback
	}
	sec := int(d / time.Second)
	if sec <= 0 {
		return 1
	}
	return sec
}
