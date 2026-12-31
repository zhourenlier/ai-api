// Package totp 基于 Go 标准库实现 RFC 6238 谷歌验证器（TOTP 2FA）与 AES-256-GCM 密钥加解密。
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	// DefaultPeriodSeconds 是标准 TOTP 时间步长（30 秒）。
	DefaultPeriodSeconds = 30
	// DefaultDigits 是标准 TOTP 动态码位数（6 位数字）。
	DefaultDigits = 6
	// DefaultSkewSteps 允许前后各偏移 1 个步长（±30s）容忍客户端轻微时钟偏差。
	DefaultSkewSteps = 1
	secretByteLength = 20
)

var (
	// ErrInvalidSecret 表示 Base32 TOTP 密钥格式非法或为空。
	ErrInvalidSecret = errors.New("invalid totp secret")
	// ErrInvalidCode 表示输入的 6 位动态验证码格式非法。
	ErrInvalidCode = errors.New("invalid totp code")
)

var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateSecret 使用密码学安全随机数生成 20 字节无填充大写 Base32 TOTP 密钥。
func GenerateSecret() (string, error) {
	raw := make([]byte, secretByteLength)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base32NoPad.EncodeToString(raw), nil
}

// BuildOTPAuthURI 按标准 otpauth://totp 规范拼接可供谷歌/微软验证器扫码绑定的 URI。
func BuildOTPAuthURI(issuer, account, secret string) string {
	cleanIssuer := strings.TrimSpace(issuer)
	if cleanIssuer == "" {
		cleanIssuer = "SaaS Admin"
	}
	cleanAccount := strings.TrimSpace(account)
	label := url.PathEscape(cleanIssuer + ":" + cleanAccount)
	q := url.Values{}
	q.Set("secret", normalizeSecret(secret))
	q.Set("issuer", cleanIssuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return fmt.Sprintf("otpauth://totp/%s?%s", label, q.Encode())
}

// GenerateCode 计算指定时刻对应的 6 位 RFC 6238 动态验证码。
func GenerateCode(secret string, now time.Time) (string, error) {
	key, err := decodeSecret(secret)
	if err != nil {
		return "", err
	}
	step := now.UTC().Unix() / DefaultPeriodSeconds
	return hotpCode(key, uint64(step)), nil
}

// VerifyCode 在 ±DefaultSkewSteps 时间窗口内以常量时间核验 6 位动态码，成功时返回命中的时间步长供防重放使用。
func VerifyCode(secret, code string, now time.Time) (int64, bool) {
	cleanCode := strings.TrimSpace(code)
	if len(cleanCode) != DefaultDigits {
		return 0, false
	}
	for _, r := range cleanCode {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	key, err := decodeSecret(secret)
	if err != nil {
		return 0, false
	}
	currentStep := now.UTC().Unix() / DefaultPeriodSeconds
	for offset := int64(-DefaultSkewSteps); offset <= DefaultSkewSteps; offset++ {
		step := currentStep + offset
		if step < 0 {
			continue
		}
		candidate := hotpCode(key, uint64(step))
		if hmac.Equal([]byte(candidate), []byte(cleanCode)) {
			return step, true
		}
	}
	return 0, false
}

// normalizeSecret 去除空白与连字符并统一转换为大写 Base32 字符串。
func normalizeSecret(secret string) string {
	cleaned := strings.ReplaceAll(strings.TrimSpace(secret), " ", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	return strings.ToUpper(cleaned)
}

// decodeSecret 将 Base32 编码密钥解码为原始 HMAC 字节密钥。
func decodeSecret(secret string) ([]byte, error) {
	normalized := normalizeSecret(secret)
	if normalized == "" {
		return nil, ErrInvalidSecret
	}
	key, err := base32NoPad.DecodeString(strings.TrimRight(normalized, "="))
	if err != nil || len(key) == 0 {
		return nil, ErrInvalidSecret
	}
	return key, nil
}

// hotpCode 按 RFC 4226 执行 HMAC-SHA1 动态截断并输出 6 位零填充十进制字符串。
func hotpCode(key []byte, counter uint64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	truncated := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])
	return fmt.Sprintf("%06d", truncated%1000000)
}
