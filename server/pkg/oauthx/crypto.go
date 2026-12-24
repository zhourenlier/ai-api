// Package oauthx 封装微信、QQ、抖音、快手等多平台第三方登录 SDK 适配与密钥加解密能力。
package oauthx

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

// SecretCipher 使用 AES-256-GCM 对第三方应用密钥与会话密钥执行加解密。
type SecretCipher struct {
	key []byte
}

// NewSecretCipher 基于配置主密钥经 SHA-256 派生 32 字节 AES-256 密钥并创建加解密器。
func NewSecretCipher(masterKey string) (*SecretCipher, error) {
	trimmed := strings.TrimSpace(masterKey)
	if trimmed == "" {
		return nil, errors.New("oauth secret master key is required")
	}
	sum := sha256.Sum256([]byte(trimmed))
	return &SecretCipher{key: sum[:]}, nil
}

// Encrypt 使用随机 12 字节 Nonce 对明文执行 AES-256-GCM 加密并返回 Base64 密文串。
func (c *SecretCipher) Encrypt(plaintext string) (string, error) {
	if c == nil || len(c.key) != 32 {
		return "", errors.New("oauth secret cipher not initialized")
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", fmt.Errorf("create aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("create gcm cipher: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt 解密 Base64 编码的 AES-256-GCM 密文并返回原始明文。
func (c *SecretCipher) Decrypt(encoded string) (string, error) {
	if c == nil || len(c.key) != 32 {
		return "", errors.New("oauth secret cipher not initialized")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", fmt.Errorf("decode secret ciphertext: %w", err)
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", fmt.Errorf("create aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("create gcm cipher: %w", err)
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("invalid secret ciphertext length")
	}
	nonce := raw[:gcm.NonceSize()]
	ciphertext := raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt secret: %w", err)
	}
	return string(plain), nil
}

// MaskSecret 返回适用于后台展示的密钥脱敏掩码（仅保留末 4 位，短密钥统一返回 ****）。
func MaskSecret(secret string) string {
	trimmed := strings.TrimSpace(secret)
	if len(trimmed) <= 6 {
		return "****"
	}
	return "****" + trimmed[len(trimmed)-4:]
}
