package keys

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// CaptchaChallenge 返回按产品、设备标识摘要与挑战 ID 存储滑动拼图目标坐标的逻辑 Key。
func CaptchaChallenge(productID int, deviceCode, captchaID string) string {
	return fmt.Sprintf("captcha:slide:challenge:%d:%s:%s", productID, hashKeyPart(deviceCode), captchaID)
}

// CaptchaTicket 返回按产品、设备标识摘要与票据值存储一次性核验票据的逻辑 Key。
func CaptchaTicket(productID int, deviceCode, ticket string) string {
	return fmt.Sprintf("captcha:slide:ticket:%d:%s:%s", productID, hashKeyPart(deviceCode), hashKeyPart(ticket))
}

// hashKeyPart 对用户输入字符串取 SHA-256 前 16 字节十六进制摘要，防止特殊字符污染 Redis Key 结构。
func hashKeyPart(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:16])
}
