package sms

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const maxSanitizedErrorRunes = 500

var (
	// ErrInvalidMessage 表示短信消息缺少必填手机号、场景或验证码，属于不可重试的永久错误。
	ErrInvalidMessage = errors.New("sms message invalid")
	// ErrTemplateNotConfigured 表示云短信通道缺少已配置的签名或模板编码，属于不可重试的永久错误。
	ErrTemplateNotConfigured = errors.New("sms template or sign name not configured")
	// ErrProviderRejected 表示短信通道明确拒绝发送（如签名/模板非法、余额不足、黑名单等），属于不可重试的永久错误。
	ErrProviderRejected = errors.New("sms provider rejected")
	// ErrProviderTransient 表示短信通道发生超时、网络抖动或服务端限流/5xx，属于可阶梯退避重试的瞬时错误。
	ErrProviderTransient = errors.New("sms provider transient error")

	phoneRedactionPattern      = regexp.MustCompile(`(\+?86)?1[3-9]\d{9}`)
	secretQueryRedactionRegexp = regexp.MustCompile(`(?i)\b(AccessKeyId|AccessKeySecret|Signature|SecretId|SecretKey|Credential|Authorization)=([^&\s,;]+)`)
	jsonCodeRedactionRegexp    = regexp.MustCompile(`(?i)("code"\s*:\s*"?)\d{4,8}("?)`)
	kvCodeRedactionRegexp      = regexp.MustCompile(`(?i)\b(code\s*[=:]\s*"?)\d{4,8}("?)`)
)

// GatewayError 封装第三方短信网关返回的结构化错误码、脱敏原因、云端流水号及可重试分级结论。
type GatewayError struct {
	Provider          string
	Code              string
	Message           string
	HTTPStatus        int
	ProviderRequestID string
	ProviderSerialNo  string
	Permanent         bool
	Cause             error
}

// Error 返回供日志与错误链使用的可读短信网关错误描述。
func (e *GatewayError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return fmt.Sprintf("%s sms error [%s]: %s", e.Provider, e.Code, e.Message)
	}
	if e.Cause != nil {
		return fmt.Sprintf("%s sms error [%s]: %v", e.Provider, e.Code, e.Cause)
	}
	return fmt.Sprintf("%s sms error [%s]", e.Provider, e.Code)
}

// Unwrap 返回底层根因错误以便标准错误链匹配。
func (e *GatewayError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// Is 使 GatewayError 按 Permanent 标记匹配 ErrProviderRejected 或 ErrProviderTransient 哨兵错误。
func (e *GatewayError) Is(target error) bool {
	if e == nil {
		return false
	}
	if target == ErrProviderRejected {
		return e.Permanent
	}
	if target == ErrProviderTransient {
		return !e.Permanent
	}
	return false
}

// IsPermanent 判断短信发送错误是否属于不可重试的永久错误（命中时 Worker 将直接转入死信队列）。
func IsPermanent(err error) bool {
	if err == nil {
		return false
	}
	var gwErr *GatewayError
	if errors.As(err, &gwErr) {
		return gwErr.Permanent
	}
	return errors.Is(err, ErrInvalidMessage) ||
		errors.Is(err, ErrTemplateNotConfigured) ||
		errors.Is(err, ErrProviderRejected)
}

// ExtractErrorMeta 从短信发送错误中提取规范化错误码、原始描述与网关回执 RequestId/SerialNo。
func ExtractErrorMeta(err error) (code, message, requestID, serialNo string) {
	if err == nil {
		return "", "", "", ""
	}
	var gwErr *GatewayError
	if errors.As(err, &gwErr) {
		code = strings.TrimSpace(gwErr.Code)
		if code == "" {
			if gwErr.Permanent {
				code = "SMS_PROVIDER_REJECTED"
			} else {
				code = "SMS_PROVIDER_TRANSIENT_ERROR"
			}
		}
		message = strings.TrimSpace(gwErr.Message)
		if message == "" && gwErr.Cause != nil {
			message = gwErr.Cause.Error()
		}
		return code, message, strings.TrimSpace(gwErr.ProviderRequestID), strings.TrimSpace(gwErr.ProviderSerialNo)
	}
	switch {
	case errors.Is(err, ErrTemplateNotConfigured):
		return "SMS_TEMPLATE_NOT_CONFIGURED", err.Error(), "", ""
	case errors.Is(err, ErrInvalidMessage):
		return "SMS_INVALID_MESSAGE", err.Error(), "", ""
	case errors.Is(err, ErrProviderRejected):
		return "SMS_PROVIDER_REJECTED", err.Error(), "", ""
	default:
		return "SMS_PROVIDER_TRANSIENT_ERROR", err.Error(), "", ""
	}
}

// SanitizeErrorMessage 抹除网关错误信息中的验证码明文、手机号、URL 凭证签名参数并截断至 500 字符。
func SanitizeErrorMessage(raw string, secrets ...string) string {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return ""
	}
	for _, secret := range secrets {
		trimmed := strings.TrimSpace(secret)
		if trimmed != "" {
			cleaned = strings.ReplaceAll(cleaned, trimmed, "[REDACTED]")
		}
	}
	cleaned = secretQueryRedactionRegexp.ReplaceAllString(cleaned, "$1=[REDACTED]")
	cleaned = jsonCodeRedactionRegexp.ReplaceAllString(cleaned, "${1}[REDACTED]${2}")
	cleaned = kvCodeRedactionRegexp.ReplaceAllString(cleaned, "${1}[REDACTED]${2}")
	cleaned = phoneRedactionPattern.ReplaceAllString(cleaned, "[REDACTED_PHONE]")

	runes := []rune(cleaned)
	if len(runes) > maxSanitizedErrorRunes {
		return string(runes[:maxSanitizedErrorRunes])
	}
	return cleaned
}
