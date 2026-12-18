package conf

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	// ProductDBSourceDefault 表示使用公共产品数据库配置。
	ProductDBSourceDefault = "default"
	// ProductDBSourceOverride 表示使用 overrides 中按产品标识指定的独立数据库配置。
	ProductDBSourceOverride = "override"
)

// ProductKeyPattern 约束产品唯一标识格式，防止非法库名或注入风险。
var ProductKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)

// ProductDBConfig 描述单个产品数据库实例（公共或独立覆盖）的连接模板与连接池参数。
type ProductDBConfig struct {
	SourceTemplate  string        `yaml:"source_template" mapstructure:"source_template"`
	ProvisionSource string        `yaml:"provision_source" mapstructure:"provision_source"`
	MaxOpenConns    int           `yaml:"max_open_conns" mapstructure:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns" mapstructure:"max_idle_conns"`
	ConnMaxIdleTime time.Duration `yaml:"conn_max_idle_time" mapstructure:"conn_max_idle_time"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime" mapstructure:"conn_max_lifetime"`
}

// ProductData 聚合所有产品子库的公共模板、按产品标识的独立覆盖配置及全局连接池缓存上限。
type ProductData struct {
	DBPrefix         string                     `yaml:"db_prefix" mapstructure:"db_prefix"`
	ProvisionTimeout time.Duration              `yaml:"provision_timeout" mapstructure:"provision_timeout"`
	MaxCachedPools   int                        `yaml:"max_cached_pools" mapstructure:"max_cached_pools"`
	Default          ProductDBConfig            `yaml:"default" mapstructure:"default"`
	Overrides        map[string]ProductDBConfig `yaml:"overrides" mapstructure:"overrides"`
}

// applyProductDefaults 为产品分库配置补充安全默认值，防止连接池参数为零导致资源失控。
func applyProductDefaults(product *ProductData) {
	if product.DBPrefix == "" {
		product.DBPrefix = "project_"
	}
	if product.ProvisionTimeout <= 0 {
		product.ProvisionTimeout = 5 * time.Minute
	}
	if product.MaxCachedPools <= 0 {
		product.MaxCachedPools = 50
	}
	if product.Default.MaxOpenConns <= 0 {
		product.Default.MaxOpenConns = 10
	}
	if product.Default.MaxIdleConns <= 0 {
		product.Default.MaxIdleConns = 2
	}
	if product.Default.ConnMaxIdleTime <= 0 {
		product.Default.ConnMaxIdleTime = 5 * time.Minute
	}
	if product.Default.ConnMaxLifetime <= 0 {
		product.Default.ConnMaxLifetime = 30 * time.Minute
	}
}

// IsValidProductKey 校验产品标识是否满足小写字母开头及 2~32 位白名单规则。
func IsValidProductKey(key string) bool {
	return ProductKeyPattern.MatchString(key)
}

// BuildProductDBName 按配置前缀和经过校验的产品标识派生唯一数据库名。
func (p ProductData) BuildProductDBName(productKey string) (string, error) {
	if !IsValidProductKey(productKey) {
		return "", fmt.Errorf("invalid product_key %q", productKey)
	}
	prefix := p.DBPrefix
	if prefix == "" {
		prefix = "project_"
	}
	return prefix + productKey, nil
}

// ResolveProductDB 按产品标识解析最终生效的数据库配置，未在 overrides 中填写的参数自动继承 default。
func (p ProductData) ResolveProductDB(productKey string) (ProductDBConfig, string) {
	base := p.Default
	if base.MaxOpenConns <= 0 {
		base.MaxOpenConns = 10
	}
	if base.MaxIdleConns <= 0 {
		base.MaxIdleConns = 2
	}
	if base.ConnMaxIdleTime <= 0 {
		base.ConnMaxIdleTime = 5 * time.Minute
	}
	if base.ConnMaxLifetime <= 0 {
		base.ConnMaxLifetime = 30 * time.Minute
	}
	override, ok := p.Overrides[productKey]
	if !ok {
		return base, ProductDBSourceDefault
	}
	merged := base
	if override.SourceTemplate != "" {
		merged.SourceTemplate = override.SourceTemplate
	}
	if override.ProvisionSource != "" {
		merged.ProvisionSource = override.ProvisionSource
	}
	if override.MaxOpenConns > 0 {
		merged.MaxOpenConns = override.MaxOpenConns
	}
	if override.MaxIdleConns > 0 {
		merged.MaxIdleConns = override.MaxIdleConns
	}
	if override.ConnMaxIdleTime > 0 {
		merged.ConnMaxIdleTime = override.ConnMaxIdleTime
	}
	if override.ConnMaxLifetime > 0 {
		merged.ConnMaxLifetime = override.ConnMaxLifetime
	}
	return merged, ProductDBSourceOverride
}

// BuildProductDSN 将数据库名安全填入连接串模板中，返回可直接打开连接池的 DSN。
func (c ProductDBConfig) BuildProductDSN(dbName string) (string, error) {
	if c.SourceTemplate == "" {
		return "", fmt.Errorf("product source_template is required")
	}
	if !strings.Contains(c.SourceTemplate, "{db}") {
		return "", fmt.Errorf("product source_template must contain {db} placeholder")
	}
	if dbName == "" || strings.ContainsAny(dbName, "`'\"\\/; ") {
		return "", fmt.Errorf("invalid product db_name %q", dbName)
	}
	return strings.ReplaceAll(c.SourceTemplate, "{db}", dbName), nil
}

// Validate 校验产品分库配置完整性；当 requireProvision 为 true 时，强制要求所有配置均提供建库账号。
func (p ProductData) Validate(requireProvision bool) error {
	if err := validateProductDBEntry("default", p.Default, requireProvision); err != nil {
		return err
	}
	for key, entry := range p.Overrides {
		if !IsValidProductKey(key) {
			return fmt.Errorf("data.product.overrides key %q must match %s", key, ProductKeyPattern.String())
		}
		merged, _ := p.ResolveProductDB(key)
		if err := validateProductDBEntry("overrides."+key, merged, requireProvision); err != nil {
			return err
		}
		if entry.SourceTemplate == "" {
			return fmt.Errorf("data.product.overrides.%s.source_template is required", key)
		}
		if requireProvision && entry.ProvisionSource == "" {
			return fmt.Errorf("data.product.overrides.%s.provision_source is required", key)
		}
	}
	return nil
}

// validateProductDBEntry 校验单条产品库配置的模板占位符与建库账号要求。
func validateProductDBEntry(label string, cfg ProductDBConfig, requireProvision bool) error {
	if cfg.SourceTemplate == "" {
		return fmt.Errorf("data.product.%s.source_template is required", label)
	}
	if !strings.Contains(cfg.SourceTemplate, "{db}") {
		return fmt.Errorf("data.product.%s.source_template must contain {db}", label)
	}
	if requireProvision && cfg.ProvisionSource == "" {
		return fmt.Errorf("data.product.%s.provision_source is required", label)
	}
	return nil
}

// SanitizeDSN 隐藏 PostgreSQL DSN（URL 或常规连接串）中的用户名密码部分，避免日志与报错泄露敏感凭据。
func SanitizeDSN(dsn string) string {
	if strings.Contains(dsn, "://") {
		if parsed, err := url.Parse(dsn); err == nil && parsed.User != nil {
			hostPart := parsed.Host + parsed.Path
			if parsed.RawQuery != "" {
				hostPart += "?" + parsed.RawQuery
			}
			return parsed.Scheme + "://***@" + hostPart
		}
	}
	at := strings.Index(dsn, "@")
	if at <= 0 {
		return dsn
	}
	return "***@" + dsn[at+1:]
}
