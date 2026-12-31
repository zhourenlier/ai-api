package keys

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// RateLimit 返回按作用域、维度与归一化标识构造的限流逻辑 Key（格式：rl:{scope}:{dimension}:{id}）。
// 对手机号、邮箱及设备码自动取 SHA-256 前 16 字节摘要，防止 Redis Key 中暴露明文 PII 或超长字符串。
func RateLimit(scope, dimension, id string) string {
	cleanScope := strings.TrimSpace(scope)
	cleanDim := strings.ToLower(strings.TrimSpace(dimension))
	cleanID := strings.TrimSpace(id)
	if shouldDigestRateLimitID(cleanDim, cleanID) {
		sum := sha256.Sum256([]byte(cleanID))
		cleanID = hex.EncodeToString(sum[:16])
	}
	return fmt.Sprintf("rl:%s:%s:%s", cleanScope, cleanDim, cleanID)
}

// shouldDigestRateLimitID 判断限流维度标识是否含 PII 或过长，需要转为固定长度摘要。
func shouldDigestRateLimitID(dimension, id string) bool {
	switch dimension {
	case "phone", "email", "device":
		return true
	default:
		return len(id) > 64
	}
}
