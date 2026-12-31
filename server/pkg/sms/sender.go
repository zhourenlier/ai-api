// Package sms 提供全系统统一的短信下发通道抽象、错误分级与脱敏、日志桩及阿里云/腾讯云原生驱动实现。
package sms

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"project.com/conf"
)

const (
	defaultHTTPTimeout   = 5 * time.Second
	maxResponseBodyBytes = 1 << 20
	defaultExpireMinutes = 5
	secondsPerMinute     = 60
)

// Message 描述单条待下发短信的标准化载荷，供日志桩及阿里云/腾讯云网关驱动统一消费。
type Message struct {
	MessageID     string
	ProductID     int
	ProductKey    string
	Phone         string
	Scene         string
	Code          string
	ExpireSeconds int
	SignName      string
	TemplateID    string
}

// SendResult 描述外部或本地短信通道成功受理单条发送请求后的回执元数据。
type SendResult struct {
	Provider          string
	ProviderRequestID string
	ProviderSerialNo  string
}

// Sender 定义统一的底层短信通道发送接口，由日志桩、阿里云 ACS3 与腾讯云 TC3 驱动实现。
type Sender interface {
	Provider() string
	Send(ctx context.Context, msg Message) (SendResult, error)
}

// NewFromConfig 按全局短信配置、顶层阿里云公共凭证与运行环境构造对应通道的 Sender 实例。
func NewFromConfig(cfg conf.SMS, topAliyun conf.Aliyun, env string, logger *slog.Logger) Sender {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	switch provider {
	case "", conf.SMSProviderLog:
		return NewLogSender(logger, cfg.IsLogCodeEnabled())
	case conf.SMSProviderAliyun:
		return NewAliyunSender(cfg, topAliyun, env)
	case conf.SMSProviderTencent:
		return NewTencentSender(cfg, env)
	default:
		if logger != nil {
			logger.Warn("unknown sms provider, fallback to log sender", "provider", provider)
		}
		return NewLogSender(logger, cfg.IsLogCodeEnabled())
	}
}

// newNoRedirectHTTPClient 创建禁用 30x 自动重定向且带独立超时的短信网关专用 HTTP 客户端。
func newNoRedirectHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// sha256Hex 计算字节序列的十六进制小写 SHA-256 摘要，供 ACS3/TC3 签名规范复用。
func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// hmacSHA256 使用指定密钥对字符串计算原始 HMAC-SHA256 摘要字节切片。
func hmacSHA256(key []byte, message string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(message))
	return mac.Sum(nil)
}

// randomHexNonce 生成密码学安全的随机十六进制防重放随机数。
func randomHexNonce(numBytes int) string {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UTC().UnixNano())
	}
	return hex.EncodeToString(buf)
}

// expireMinutesFromSeconds 将有效期秒数向上规整为正整数分钟数，未传时回退 5 分钟。
func expireMinutesFromSeconds(seconds int) int {
	if seconds <= 0 {
		return defaultExpireMinutes
	}
	minutes := (seconds + secondsPerMinute - 1) / secondsPerMinute
	if minutes < 1 {
		return 1
	}
	return minutes
}
