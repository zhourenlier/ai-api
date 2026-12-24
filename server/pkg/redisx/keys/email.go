package keys

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// EmailCode 返回按产品、业务场景与小写邮箱存储当前有效邮箱验证码及错误计数的逻辑 Key。
func EmailCode(productID int, scene, email string) string {
	return fmt.Sprintf("email:code:%d:%s:%s", productID, scene, email)
}

// EmailCooldown 返回按产品、业务场景与小写邮箱限制重发冷却窗口的逻辑 Key。
func EmailCooldown(productID int, scene, email string) string {
	return fmt.Sprintf("email:cooldown:%d:%s:%s", productID, scene, email)
}

// EmailIdempotency 返回按产品、业务场景、小写邮箱及幂等键摘要防重放的逻辑 Key。
func EmailIdempotency(productID int, scene, email, idempotencyKey string) string {
	sum := sha256.Sum256([]byte(idempotencyKey))
	digest := hex.EncodeToString(sum[:16])
	return fmt.Sprintf("email:idem:%d:%s:%s:%s", productID, scene, email, digest)
}

// EmailDailyCount 返回按产品、小写邮箱与自然日统计邮件发送次数的逻辑 Key。
func EmailDailyCount(productID int, email, date string) string {
	return fmt.Sprintf("email:daily:%d:%s:%s", productID, email, date)
}

// LockUserEmailRegister 返回产品子库邮箱首次自动注册防并发重复建号的分布式锁逻辑 Key。
func LockUserEmailRegister(productID int, email string) string {
	return fmt.Sprintf("lock:user:register-email:%d:%s", productID, email)
}
