package keys

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// SMSCode 返回按产品、业务场景与手机号存储当前有效短信验证码及错误计数的逻辑 Key。
func SMSCode(productID int, scene, phone string) string {
	return fmt.Sprintf("sms:code:%d:%s:%s", productID, scene, phone)
}

// SMSCooldown 返回按产品、业务场景与手机号限制重发冷却窗口的逻辑 Key。
func SMSCooldown(productID int, scene, phone string) string {
	return fmt.Sprintf("sms:cooldown:%d:%s:%s", productID, scene, phone)
}

// SMSIdempotency 返回按产品、业务场景、手机号及幂等键摘要防重放的逻辑 Key。
func SMSIdempotency(productID int, scene, phone, idempotencyKey string) string {
	sum := sha256.Sum256([]byte(idempotencyKey))
	digest := hex.EncodeToString(sum[:16])
	return fmt.Sprintf("sms:idem:%d:%s:%s:%s", productID, scene, phone, digest)
}

// SMSDailyCount 返回按产品、手机号与自然日统计短信发送次数的逻辑 Key。
func SMSDailyCount(productID int, phone, date string) string {
	return fmt.Sprintf("sms:daily:%d:%s:%s", productID, phone, date)
}

// LockUserPhoneRegister 返回产品子库手机号首次自动注册防并发重复建号的分布式锁逻辑 Key。
func LockUserPhoneRegister(productID int, phone string) string {
	return fmt.Sprintf("lock:user:register-phone:%d:%s", productID, phone)
}
