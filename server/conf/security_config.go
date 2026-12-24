package conf

import (
	"fmt"
	"strings"
	"time"
)

const (
	// CryptoModeOff 表示关闭客户端请求/响应加密，全量明文传输。
	CryptoModeOff = "off"
	// CryptoModeOptional 表示兼容模式：携带加密头时解密请求并加密响应，未携带时明文透传。
	CryptoModeOptional = "optional"
	// CryptoModeRequired 表示强制加密模式：业务请求必须携带有效加密信封。
	CryptoModeRequired = "required"

	// MinInternalSecretLength 定义 sysKey 子系统签名密钥的最小字节长度。
	MinInternalSecretLength = 32
)

// InternalClient 描述单个接入内部 sysKey 鉴权的子系统配置。
type InternalClient struct {
	ClientID        string   `yaml:"client_id" mapstructure:"client_id"`
	Name            string   `yaml:"name" mapstructure:"name"`
	Status          int      `yaml:"status" mapstructure:"status"`
	Secrets         []string `yaml:"secrets" mapstructure:"secrets"`
	AllowedProducts []string `yaml:"allowed_products" mapstructure:"allowed_products"`
	IPWhitelist     []string `yaml:"ip_whitelist" mapstructure:"ip_whitelist"`
	EncryptRequired bool     `yaml:"encrypt_required" mapstructure:"encrypt_required"`
}

// InternalAuth 描述用户端 api 服务的内部 sysKey 鉴权全局开关、时效、禁止路由黑名单与子系统列表。
type InternalAuth struct {
	Enabled      bool             `yaml:"enabled" mapstructure:"enabled"`
	MaxTTL       time.Duration    `yaml:"max_ttl" mapstructure:"max_ttl"`
	ClockSkew    time.Duration    `yaml:"clock_skew" mapstructure:"clock_skew"`
	DeniedRoutes []string         `yaml:"denied_routes" mapstructure:"denied_routes"`
	Clients      []InternalClient `yaml:"clients" mapstructure:"clients"`
}

// Crypto 描述客户端请求与响应 data 的全局混合加密配置（单开关 + 单 RSA 私钥对）。
type Crypto struct {
	Mode           string `yaml:"mode" mapstructure:"mode"`
	PrivateKeyFile string `yaml:"private_key_file" mapstructure:"private_key_file"`
}

// NormalizedMode 返回规范化后的小写加密模式，缺省为 off。
func (c Crypto) NormalizedMode() string {
	mode := strings.ToLower(strings.TrimSpace(c.Mode))
	if mode == "" {
		return CryptoModeOff
	}
	return mode
}

// ValidateSecurityConfigs 校验内部鉴权与传输加密配置的合法性，防止不安全或重复配置带病启动。
func (c *Configs) ValidateSecurityConfigs() error {
	if err := validateInternalAuth(c.Server.Env, c.InternalAuth); err != nil {
		return err
	}
	return validateCrypto(c.Crypto)
}

// applySecurityDefaults 为内部鉴权与传输加密配置填充安全默认值。
func applySecurityDefaults(config *Configs) {
	if config.InternalAuth.MaxTTL <= 0 {
		config.InternalAuth.MaxTTL = 5 * time.Minute
	}
	if config.InternalAuth.ClockSkew <= 0 {
		config.InternalAuth.ClockSkew = 30 * time.Second
	}
	config.Crypto.Mode = config.Crypto.NormalizedMode()
	config.Crypto.PrivateKeyFile = strings.TrimSpace(config.Crypto.PrivateKeyFile)
}

// validateInternalAuth 校验 sysKey 子系统配置的唯一性、密钥强度与生产 IP 白名单要求。
func validateInternalAuth(env string, cfg InternalAuth) error {
	if !cfg.Enabled {
		return nil
	}
	seen := make(map[string]struct{}, len(cfg.Clients))
	isProd := strings.EqualFold(strings.TrimSpace(env), "prod") || strings.EqualFold(strings.TrimSpace(env), "production")
	for _, client := range cfg.Clients {
		cid := strings.TrimSpace(client.ClientID)
		if cid == "" {
			return fmt.Errorf("internal_auth.clients contains empty client_id")
		}
		if _, exists := seen[cid]; exists {
			return fmt.Errorf("duplicate internal_auth client_id %q", cid)
		}
		seen[cid] = struct{}{}
		if err := validateClientSecrets(cid, client.Secrets); err != nil {
			return err
		}
		if isProd && len(client.IPWhitelist) == 0 {
			return fmt.Errorf("internal_auth client %q requires non-empty ip_whitelist in prod", cid)
		}
	}
	return nil
}

// validateClientSecrets 校验单个子系统的所有签名密钥均非空且长度不少于最小安全阈值。
func validateClientSecrets(clientID string, secrets []string) error {
	if len(secrets) == 0 {
		return fmt.Errorf("internal_auth client %q must configure at least one secret", clientID)
	}
	for _, sec := range secrets {
		if len(strings.TrimSpace(sec)) < MinInternalSecretLength {
			return fmt.Errorf("internal_auth client %q secret must be at least %d bytes", clientID, MinInternalSecretLength)
		}
	}
	return nil
}

// validateCrypto 校验全局加密模式枚举与开启时的私钥路径配置。
func validateCrypto(cfg Crypto) error {
	mode := cfg.NormalizedMode()
	switch mode {
	case CryptoModeOff:
		return nil
	case CryptoModeOptional, CryptoModeRequired:
		if strings.TrimSpace(cfg.PrivateKeyFile) == "" {
			return fmt.Errorf("crypto.private_key_file is required when crypto.mode=%q", mode)
		}
		return nil
	default:
		return fmt.Errorf("invalid crypto.mode %q: must be off, optional or required", cfg.Mode)
	}
}
