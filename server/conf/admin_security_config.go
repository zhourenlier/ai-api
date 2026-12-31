package conf

import (
	"net/netip"
	"strings"
	"time"
)

// AdminLockoutConfig 描述管理员连续登录失败锁定策略。
type AdminLockoutConfig struct {
	Enabled      *bool         `yaml:"enabled" mapstructure:"enabled"`
	MaxFailures  int           `yaml:"max_failures" mapstructure:"max_failures"`
	Window       time.Duration `yaml:"window" mapstructure:"window"`
	LockDuration time.Duration `yaml:"lock_duration" mapstructure:"lock_duration"`
}

// IsEnabled 返回登录失败锁定是否开启，未显式配置时默认开启。
func (c AdminLockoutConfig) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// AdminPasswordPolicy 描述管理员密码复杂度与定期修改提醒策略。
type AdminPasswordPolicy struct {
	MinLength      int `yaml:"min_length" mapstructure:"min_length"`
	MinCharClasses int `yaml:"min_char_classes" mapstructure:"min_char_classes"`
	MaxAgeDays     int `yaml:"max_age_days" mapstructure:"max_age_days"`
}

// AdminTOTPConfig 描述管理员谷歌验证器（TOTP 2FA）签发名与加密密钥。
type AdminTOTPConfig struct {
	Issuer    string `yaml:"issuer" mapstructure:"issuer"`
	SecretKey string `yaml:"secret_key" mapstructure:"secret_key"`
}

// AdminSecurity 聚合管理后台全局 IP 白名单、登录失败锁定、密码策略与 TOTP 配置。
type AdminSecurity struct {
	IPWhitelist []string            `yaml:"ip_whitelist" mapstructure:"ip_whitelist"`
	Lockout     AdminLockoutConfig  `yaml:"lockout" mapstructure:"lockout"`
	Password    AdminPasswordPolicy `yaml:"password" mapstructure:"password"`
	TOTP        AdminTOTPConfig     `yaml:"totp" mapstructure:"totp"`
}

// EffectiveTOTPSecret 返回用于加密存储管理员 TOTP 密钥的主密钥，留空时依次回退 oauth.secret_key 与 jwt_auth.key。
func (c *Configs) EffectiveTOTPSecret() string {
	if c == nil {
		return ""
	}
	if s := strings.TrimSpace(c.AdminSecurity.TOTP.SecretKey); s != "" {
		return s
	}
	if s := strings.TrimSpace(c.OAuth.SecretKey); s != "" {
		return s
	}
	return strings.TrimSpace(c.JwtAuth.Key)
}

// IsAdminIPAllowed 校验来源 IP 是否命中全局管理端 IP/CIDR 白名单；白名单为空时放行所有 IP。
func (s AdminSecurity) IsAdminIPAllowed(rawIP string) bool {
	if len(s.IPWhitelist) == 0 {
		return true
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(rawIP))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, entry := range s.IPWhitelist {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		if strings.Contains(trimmed, "/") {
			if prefix, parseErr := netip.ParsePrefix(trimmed); parseErr == nil && prefix.Contains(addr) {
				return true
			}
			continue
		}
		if allowed, parseErr := netip.ParseAddr(trimmed); parseErr == nil && allowed.Unmap() == addr {
			return true
		}
	}
	return false
}

// applyAdminSecurityDefaults 为管理端安全配置填充合理默认值。
func applyAdminSecurityDefaults(cfg *AdminSecurity) {
	if cfg == nil {
		return
	}
	if cfg.Lockout.Enabled == nil {
		enabled := true
		cfg.Lockout.Enabled = &enabled
	}
	if cfg.Lockout.MaxFailures <= 0 {
		cfg.Lockout.MaxFailures = 5
	}
	if cfg.Lockout.Window <= 0 {
		cfg.Lockout.Window = 15 * time.Minute
	}
	if cfg.Lockout.LockDuration <= 0 {
		cfg.Lockout.LockDuration = 15 * time.Minute
	}
	if cfg.Password.MinLength < 12 {
		cfg.Password.MinLength = 12
	}
	if cfg.Password.MinCharClasses <= 0 || cfg.Password.MinCharClasses > 4 {
		cfg.Password.MinCharClasses = 3
	}
	if cfg.Password.MaxAgeDays < 0 {
		cfg.Password.MaxAgeDays = 0
	}
	if strings.TrimSpace(cfg.TOTP.Issuer) == "" {
		cfg.TOTP.Issuer = "SaaS Admin"
	}
}
