package keys

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// AlertSilence 返回按告警键摘要生成的 Redis 静默去重键，避免原始告警键含特殊字符或超长。
func AlertSilence(alertKey string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(alertKey)))
	return "alert:silence:" + hex.EncodeToString(sum[:16])
}
