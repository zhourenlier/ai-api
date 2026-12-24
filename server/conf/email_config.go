package conf

import (
	"strings"
	"time"
)

const (
	// EmailProviderLog 表示默认日志桩邮件通道（不调用外部 SMTP/API，仅记录结构化验证码日志）。
	EmailProviderLog = "log"
	// EmailProviderSMTP 表示标准 SMTP 真实发信通道（支持 465 隐式 SSL/TLS 与 587 STARTTLS）。
	EmailProviderSMTP = "smtp"
)

// EmailSMTP 描述标准 SMTP 发信服务器的连接、TLS、认证与发件人配置。
type EmailSMTP struct {
	Host     string        `yaml:"host" mapstructure:"host"`
	Port     int           `yaml:"port" mapstructure:"port"`
	TLS      bool          `yaml:"tls" mapstructure:"tls"`
	Identity string        `yaml:"identity" mapstructure:"identity"`
	From     string        `yaml:"from" mapstructure:"from"`
	Username string        `yaml:"username" mapstructure:"username"`
	Password string        `yaml:"password" mapstructure:"password"`
	Timeout  time.Duration `yaml:"timeout" mapstructure:"timeout"`
}

// Email 描述统一邮件发送通道、模板目录、验证码有效期、防刷冷却与日志打印开关配置。
type Email struct {
	Provider           string        `yaml:"provider" mapstructure:"provider"`
	BrandName          string        `yaml:"brand_name" mapstructure:"brand_name"`
	TemplateDir        string        `yaml:"template_dir" mapstructure:"template_dir"`
	CodeLength         int           `yaml:"code_length" mapstructure:"code_length"`
	CodeTTL            time.Duration `yaml:"code_ttl" mapstructure:"code_ttl"`
	ResendCooldown     time.Duration `yaml:"resend_cooldown" mapstructure:"resend_cooldown"`
	MaxVerifyAttempts  int           `yaml:"max_verify_attempts" mapstructure:"max_verify_attempts"`
	DailyLimitPerEmail int           `yaml:"daily_limit_per_email" mapstructure:"daily_limit_per_email"`
	LogCodeEnabled     *bool         `yaml:"log_code_enabled" mapstructure:"log_code_enabled"`
	SMTP               EmailSMTP     `yaml:"smtp" mapstructure:"smtp"`
}

// IsLogCodeEnabled 返回是否在消费下发日志中输出明文验证码（未显式配置时默认开启，便于开发联调）。
func (e Email) IsLogCodeEnabled() bool {
	return e.LogCodeEnabled == nil || *e.LogCodeEnabled
}

// applyEmailDefaults 填充统一邮件发送与验证码核验的安全默认参数（默认 10 分钟有效、60 秒冷却、日限 20 封）。
func applyEmailDefaults(email *Email) {
	if email == nil {
		return
	}
	email.Provider = strings.ToLower(strings.TrimSpace(email.Provider))
	email.BrandName = strings.TrimSpace(email.BrandName)
	email.TemplateDir = strings.TrimSpace(email.TemplateDir)
	if email.Provider == "" {
		email.Provider = EmailProviderLog
	}
	if email.CodeLength < 4 || email.CodeLength > 8 {
		email.CodeLength = 6
	}
	if email.CodeTTL <= 0 {
		email.CodeTTL = 10 * time.Minute
	}
	if email.ResendCooldown <= 0 {
		email.ResendCooldown = 60 * time.Second
	}
	if email.MaxVerifyAttempts <= 0 {
		email.MaxVerifyAttempts = 5
	}
	if email.DailyLimitPerEmail <= 0 {
		email.DailyLimitPerEmail = 20
	}
	if email.LogCodeEnabled == nil {
		enabled := true
		email.LogCodeEnabled = &enabled
	}
	email.SMTP.Host = strings.TrimSpace(email.SMTP.Host)
	email.SMTP.Identity = strings.TrimSpace(email.SMTP.Identity)
	email.SMTP.From = strings.TrimSpace(email.SMTP.From)
	email.SMTP.Username = strings.TrimSpace(email.SMTP.Username)
	if email.SMTP.Port <= 0 {
		if email.SMTP.TLS {
			email.SMTP.Port = 465
		} else {
			email.SMTP.Port = 587
		}
	}
	if email.SMTP.Timeout <= 0 {
		email.SMTP.Timeout = 10 * time.Second
	}
}
