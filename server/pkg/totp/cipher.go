package totp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"strings"
)

const cipherVersionPrefix = "v1:"

// Cipher 负责将管理员 TOTP Base32 密钥以 AES-256-GCM 加密后落库存储。
type Cipher struct {
	key []byte
}

// NewCipher 基于主密钥经 SHA-256 派生固定 32 字节 AES-256 密钥。
func NewCipher(masterSecret string) *Cipher {
	trimmed := strings.TrimSpace(masterSecret)
	if trimmed == "" {
		return &Cipher{}
	}
	sum := sha256.Sum256([]byte("admin-totp:" + trimmed))
	return &Cipher{key: sum[:]}
}

// Encrypt 将 TOTP 明文密钥加密为带版本前缀的 Base64 密文字符串。
func (c *Cipher) Encrypt(plaintext string) (string, error) {
	if c == nil || len(c.key) != 32 {
		return "", errors.New("totp cipher master secret not configured")
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return cipherVersionPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt 解密存储于数据库的 TOTP 密文字符串并还原 Base32 密钥。
func (c *Cipher) Decrypt(encoded string) (string, error) {
	if c == nil || len(c.key) != 32 {
		return "", errors.New("totp cipher master secret not configured")
	}
	trimmed := strings.TrimSpace(encoded)
	if !strings.HasPrefix(trimmed, cipherVersionPrefix) {
		return "", errors.New("invalid totp ciphertext format")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(trimmed, cipherVersionPrefix))
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonceSize := gcm.NonceSize()
	if len(raw) <= nonceSize {
		return "", errors.New("totp ciphertext truncated")
	}
	plain, err := gcm.Open(nil, raw[:nonceSize], raw[nonceSize:], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
