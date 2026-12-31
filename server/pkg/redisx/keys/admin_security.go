package keys

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// AdminLoginFail 返回按小写用户名记录管理员连续登录失败次数的逻辑 Key。
func AdminLoginFail(username string) string {
	return "admin:login:fail:" + strings.ToLower(strings.TrimSpace(username))
}

// AdminLoginLock 返回按小写用户名标记管理员处于登录锁定状态的逻辑 Key。
func AdminLoginLock(username string) string {
	return "admin:login:lock:" + strings.ToLower(strings.TrimSpace(username))
}

// AdminTOTPPending 返回保存管理员待确认绑定 TOTP 临时密文的逻辑 Key。
func AdminTOTPPending(adminID int) string {
	return fmt.Sprintf("admin:totp:pending:%d", adminID)
}

// AdminTOTPChallenge 返回保存两步登录一次性 Challenge 票据的逻辑 Key（按票据 SHA-256 摘要索引）。
func AdminTOTPChallenge(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return "admin:totp:challenge:" + hex.EncodeToString(sum[:16])
}

// AdminTOTPUsedStep 返回标记管理员某 30 秒步长 TOTP 动态码已消费的防重放逻辑 Key。
func AdminTOTPUsedStep(adminID int, step int64) string {
	return fmt.Sprintf("admin:totp:used:%d:%d", adminID, step)
}
