package conf

import (
	"strings"
	"time"
)

// OAuth 描述第三方多平台登录的密钥加密、State 有效期与出站 HTTP 超时配置。
type OAuth struct {
	SecretKey            string        `yaml:"secret_key" mapstructure:"secret_key"`
	StateTTL             time.Duration `yaml:"state_ttl" mapstructure:"state_ttl"`
	HTTPTimeout          time.Duration `yaml:"http_timeout" mapstructure:"http_timeout"`
	SessionKeyTTL        time.Duration `yaml:"session_key_ttl" mapstructure:"session_key_ttl"`
	AllowedRedirectHosts []string      `yaml:"allowed_redirect_hosts" mapstructure:"allowed_redirect_hosts"`
}

// EffectiveSecretKey 返回用于加解密第三方 AppSecret 与 session_key 的主密钥，未单独配置时安全回退至 jwt_auth.key。
func (o OAuth) EffectiveSecretKey(fallbackJWTKey string) string {
	if key := strings.TrimSpace(o.SecretKey); key != "" {
		return key
	}
	return strings.TrimSpace(fallbackJWTKey)
}

// applyOAuthDefaults 为未显式填写的第三方登录配置填充安全默认值。
func applyOAuthDefaults(cfg *OAuth) {
	if cfg == nil {
		return
	}
	if cfg.StateTTL <= 0 {
		cfg.StateTTL = 5 * time.Minute
	}
	if cfg.HTTPTimeout <= 0 {
		cfg.HTTPTimeout = 8 * time.Second
	}
	if cfg.SessionKeyTTL <= 0 {
		cfg.SessionKeyTTL = 2 * time.Hour
	}
}
