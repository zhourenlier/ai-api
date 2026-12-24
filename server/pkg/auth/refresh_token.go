package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

const refreshSecretByteLen = 32

// GenerateRefreshToken 生成形如 <sid>.<32字节随机base64url> 的不透明刷新凭证及其 SHA-256 十六进制哈希。
func GenerateRefreshToken(sessionID string) (string, string, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return "", "", fmt.Errorf("sessionID is required for refresh token")
	}
	raw := make([]byte, refreshSecretByteLen)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate refresh secret: %w", err)
	}
	secret := base64.RawURLEncoding.EncodeToString(raw)
	token := sid + "." + secret
	return token, HashRefreshToken(token), nil
}

// ParseRefreshToken 解析客户端提交的刷新凭证，提取会话主键 sid 并计算整串 SHA-256 哈希。
func ParseRefreshToken(rawToken string) (string, string, bool) {
	trimmed := strings.TrimSpace(rawToken)
	dot := strings.IndexByte(trimmed, '.')
	if dot <= 0 || dot >= len(trimmed)-1 {
		return "", "", false
	}
	sid := trimmed[:dot]
	secret := trimmed[dot+1:]
	if len(sid) < 8 || len(sid) > 64 || len(secret) < 16 {
		return "", "", false
	}
	return sid, HashRefreshToken(trimmed), true
}

// HashRefreshToken 对刷新凭证原串计算 SHA-256 十六进制摘要，数据库仅保存该摘要。
func HashRefreshToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}
