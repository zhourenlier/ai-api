package model

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	// CancelledUserNickname 表示用户注销后统一展示的占位昵称。
	CancelledUserNickname = "已注销用户"
)

var (
	usernamePattern  = regexp.MustCompile(`^[A-Za-z0-9_]{3,32}$`)
	phonePattern     = regexp.MustCompile(`^[+]?[0-9]{6,20}$`)
	smsCodePattern   = regexp.MustCompile(`^[0-9]{4,8}$`)
	emailPattern     = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}$`)
	avatarKeyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/\-]{0,254}$`)
)

// ValidateUsername 校验新注册或后台新建的用户名格式（3~32 位字母、数字或下划线）。
func ValidateUsername(raw string) (string, string) {
	username := strings.TrimSpace(raw)
	if !usernamePattern.MatchString(username) {
		return "", "用户名需为 3~32 位字母、数字或下划线"
	}
	return username, ""
}

// ValidatePassword 校验用户明文密码长度（8~128 字符）。
func ValidatePassword(password string) string {
	if len(password) < 8 || len(password) > 128 {
		return "密码长度需为 8~128 字符"
	}
	return ""
}

// ValidateNickname 校验用户昵称（去除首尾空白后 1~64 字符）。
func ValidateNickname(raw string) (string, string) {
	nickname := strings.TrimSpace(raw)
	count := utf8.RuneCountInString(nickname)
	if count == 0 || count > 64 {
		return "", "昵称不能为空且不超过 64 字符"
	}
	return nickname, ""
}

// ValidatePhone 校验并清洗必填手机号，格式须符合全系统统一手机号规则（6~20 位数字，可选 + 前缀）。
func ValidatePhone(raw string) (string, string) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "", "手机号不能为空"
	}
	if !phonePattern.MatchString(cleaned) {
		return "", "手机号格式不正确（需为 6~20 位数字，可选 + 前缀）"
	}
	return cleaned, ""
}

// ValidateSmsCode 校验并清洗短信验证码格式（4~8 位纯数字）。
func ValidateSmsCode(raw string) (string, string) {
	cleaned := strings.TrimSpace(raw)
	if !smsCodePattern.MatchString(cleaned) {
		return "", "验证码格式不正确（需为 4~8 位数字）"
	}
	return cleaned, ""
}

// ValidateEmail 校验并标准化必填邮箱（去除首尾空白并统一转为小写，长度不超过 128）。
func ValidateEmail(raw string) (string, string) {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	if cleaned == "" {
		return "", "邮箱不能为空"
	}
	if len(cleaned) > 128 || !emailPattern.MatchString(cleaned) {
		return "", "邮箱格式不正确"
	}
	return cleaned, ""
}

// ValidateEmailCode 校验并清洗邮箱验证码格式（4~8 位纯数字）。
func ValidateEmailCode(raw string) (string, string) {
	cleaned := strings.TrimSpace(raw)
	if !smsCodePattern.MatchString(cleaned) {
		return "", "验证码格式不正确（需为 4~8 位数字）"
	}
	return cleaned, ""
}

// ValidateOptionalPhone 校验并清洗可选手机号，空字符串返回 nil。
func ValidateOptionalPhone(raw *string) (*string, string) {
	if raw == nil {
		return nil, ""
	}
	cleaned := strings.TrimSpace(*raw)
	if cleaned == "" {
		return nil, ""
	}
	if !phonePattern.MatchString(cleaned) {
		return nil, "手机号格式不正确（需为 6~20 位数字，可选 + 前缀）"
	}
	return &cleaned, ""
}

// ValidateOptionalEmail 校验并标准化可选邮箱（统一转小写），空字符串返回 nil。
func ValidateOptionalEmail(raw *string) (*string, string) {
	if raw == nil {
		return nil, ""
	}
	cleaned := strings.ToLower(strings.TrimSpace(*raw))
	if cleaned == "" {
		return nil, ""
	}
	if len(cleaned) > 128 || !emailPattern.MatchString(cleaned) {
		return nil, "邮箱格式不正确"
	}
	return &cleaned, ""
}

// ValidateAvatarKey 校验可选头像对象存储 Key（允许空串，非空须为合法相对对象 Key，禁止 URL 与路径穿越）。
func ValidateAvatarKey(raw string) (string, string) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "", ""
	}
	if len(cleaned) > 255 {
		return "", "头像对象 Key 长度不能超过 255 字符"
	}
	lower := strings.ToLower(cleaned)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(cleaned, "/") || strings.Contains(cleaned, "://") {
		return "", "头像仅支持存储对象 Key，请勿传入完整 URL 或以斜杠开头"
	}
	if strings.Contains(cleaned, "..") || strings.Contains(cleaned, "//") {
		return "", "头像对象 Key 包含非法路径片段"
	}
	if !avatarKeyPattern.MatchString(cleaned) {
		return "", "头像对象 Key 格式不正确"
	}
	return cleaned, ""
}

// ValidateRemark 校验可选后台备注（不超过 600 字符），空字符串返回 nil。
func ValidateRemark(raw *string) (*string, string) {
	if raw == nil {
		return nil, ""
	}
	cleaned := strings.TrimSpace(*raw)
	if cleaned == "" {
		return nil, ""
	}
	if utf8.RuneCountInString(cleaned) > 600 {
		return nil, "系统备注不能超过 600 字符"
	}
	return &cleaned, ""
}

// MaskPhone 对手机号执行脱敏展示，保留前 3 位与后 4 位。
func MaskPhone(phone *string) *string {
	if phone == nil {
		return nil
	}
	value := strings.TrimSpace(*phone)
	if value == "" {
		return nil
	}
	runes := []rune(value)
	var masked string
	if len(runes) <= 7 {
		masked = string(runes[:1]) + "****" + string(runes[len(runes)-1:])
	} else {
		masked = string(runes[:3]) + "****" + string(runes[len(runes)-4:])
	}
	return &masked
}

// MaskEmail 对邮箱执行脱敏展示，隐藏用户名中段并保留域名。
func MaskEmail(email *string) *string {
	if email == nil {
		return nil
	}
	value := strings.TrimSpace(*email)
	if value == "" {
		return nil
	}
	at := strings.IndexByte(value, '@')
	if at <= 0 {
		return &value
	}
	local := []rune(value[:at])
	domain := value[at:]
	var masked string
	if len(local) <= 2 {
		masked = string(local[:1]) + "***" + domain
	} else {
		masked = string(local[:2]) + "***" + domain
	}
	return &masked
}
