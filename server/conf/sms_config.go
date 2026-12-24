package conf

import (
	"strings"
	"time"
)

const (
	// SMSProviderLog 表示默认日志桩短信通道（不调用外部网关，仅记录结构化验证码日志）。
	SMSProviderLog = "log"
)

// SMS 描述统一短信发送通道、验证码有效期、防刷冷却与日志打印开关配置。
type SMS struct {
	Provider           string        `yaml:"provider" mapstructure:"provider"`
	CodeLength         int           `yaml:"code_length" mapstructure:"code_length"`
	CodeTTL            time.Duration `yaml:"code_ttl" mapstructure:"code_ttl"`
	ResendCooldown     time.Duration `yaml:"resend_cooldown" mapstructure:"resend_cooldown"`
	MaxVerifyAttempts  int           `yaml:"max_verify_attempts" mapstructure:"max_verify_attempts"`
	DailyLimitPerPhone int           `yaml:"daily_limit_per_phone" mapstructure:"daily_limit_per_phone"`
	LogCodeEnabled     *bool         `yaml:"log_code_enabled" mapstructure:"log_code_enabled"`
}

// IsLogCodeEnabled 返回是否在消费下发日志中输出明文验证码（未显式配置时默认开启，便于开发联调）。
func (s SMS) IsLogCodeEnabled() bool {
	return s.LogCodeEnabled == nil || *s.LogCodeEnabled
}

// applySMSDefaults 填充统一短信发送与验证码核验的安全默认参数。
func applySMSDefaults(sms *SMS) {
	if sms == nil {
		return
	}
	sms.Provider = strings.ToLower(strings.TrimSpace(sms.Provider))
	if sms.Provider == "" {
		sms.Provider = SMSProviderLog
	}
	if sms.CodeLength < 4 || sms.CodeLength > 8 {
		sms.CodeLength = 6
	}
	if sms.CodeTTL <= 0 {
		sms.CodeTTL = 5 * time.Minute
	}
	if sms.ResendCooldown <= 0 {
		sms.ResendCooldown = 60 * time.Second
	}
	if sms.MaxVerifyAttempts <= 0 {
		sms.MaxVerifyAttempts = 5
	}
	if sms.DailyLimitPerPhone <= 0 {
		sms.DailyLimitPerPhone = 20
	}
	if sms.LogCodeEnabled == nil {
		enabled := true
		sms.LogCodeEnabled = &enabled
	}
}
