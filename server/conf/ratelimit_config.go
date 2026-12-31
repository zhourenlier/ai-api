package conf

import (
	"strings"
	"time"
)

const (
	// DefaultRateLimitShardLimit 是本地降级令牌桶单个分片默认最大容量（16 分片总上限 16384）。
	DefaultRateLimitShardLimit = 1024
	// DefaultRateLimitFallbackRatio 是 Redis 异常降级到本地限流时的默认阈值比例。
	DefaultRateLimitFallbackRatio = 1.0
)

// RateLimitBucket 描述单个限流维度的配额、窗口时长与突发容量。
type RateLimitBucket struct {
	Limit  int           `yaml:"limit" mapstructure:"limit"`
	Window time.Duration `yaml:"window" mapstructure:"window"`
	Burst  int           `yaml:"burst" mapstructure:"burst"`
}

// EffectiveBurst 返回生效的突发容量（未配置或非正值时回退为 Limit）。
func (b RateLimitBucket) EffectiveBurst() int {
	if b.Burst > 0 {
		return b.Burst
	}
	return b.Limit
}

// RateLimitRule 描述单条 HTTP 路由的限流作用域、启用状态与各维度阈值。
type RateLimitRule struct {
	Method     string                     `yaml:"method" mapstructure:"method"`
	Path       string                     `yaml:"path" mapstructure:"path"`
	Scope      string                     `yaml:"scope" mapstructure:"scope"`
	Enabled    *bool                      `yaml:"enabled" mapstructure:"enabled"`
	Dimensions map[string]RateLimitBucket `yaml:"dimensions" mapstructure:"dimensions"`
	SysKey     *RateLimitBucket           `yaml:"syskey" mapstructure:"syskey"`
}

// IsEnabled 返回该条限流规则是否启用，未显式设置时默认启用。
func (r RateLimitRule) IsEnabled() bool {
	return r.Enabled == nil || *r.Enabled
}

// RateLimit 描述全局限流开关、观察模式、本地降级参数、内部 sysKey 默认配额与路由规则表。
type RateLimit struct {
	Enabled            *bool           `yaml:"enabled" mapstructure:"enabled"`
	DryRun             bool            `yaml:"dry_run" mapstructure:"dry_run"`
	LocalShardLimit    int             `yaml:"local_shard_limit" mapstructure:"local_shard_limit"`
	LocalFallbackRatio float64         `yaml:"local_fallback_ratio" mapstructure:"local_fallback_ratio"`
	SysKeyDefault      RateLimitBucket `yaml:"syskey_default" mapstructure:"syskey_default"`
	Rules              []RateLimitRule `yaml:"rules" mapstructure:"rules"`
}

// IsEnabled 返回全局限流总开关是否启用，未显式配置时默认开启。
func (c RateLimit) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// FindRule 按 HTTP 方法与路由模板精确查找生效的限流规则。
func (c RateLimit) FindRule(method, fullPath string) (RateLimitRule, bool) {
	upperMethod := strings.ToUpper(strings.TrimSpace(method))
	trimmedPath := strings.TrimSpace(fullPath)
	for _, rule := range c.Rules {
		if strings.ToUpper(strings.TrimSpace(rule.Method)) == upperMethod && strings.TrimSpace(rule.Path) == trimmedPath {
			return rule, true
		}
	}
	return RateLimitRule{}, false
}

// DimensionBucket 查询指定作用域的业务层补充限流维度配额（如 phone / email）。
func (c RateLimit) DimensionBucket(scope, dimension string) (RateLimitBucket, bool) {
	for _, rule := range c.Rules {
		if rule.Scope != scope || !rule.IsEnabled() {
			continue
		}
		bucket, ok := rule.Dimensions[dimension]
		if ok && bucket.Limit > 0 && bucket.Window > 0 {
			return bucket, true
		}
	}
	return RateLimitBucket{}, false
}

// applyRateLimitDefaults 填充限流全局默认值并将默认 23 条路由规则与用户自定义覆盖项合并。
func applyRateLimitDefaults(cfg *RateLimit) {
	if cfg == nil {
		return
	}
	if cfg.Enabled == nil {
		enabled := true
		cfg.Enabled = &enabled
	}
	if cfg.LocalShardLimit <= 0 {
		cfg.LocalShardLimit = DefaultRateLimitShardLimit
	}
	if cfg.LocalFallbackRatio <= 0 || cfg.LocalFallbackRatio > 1 {
		cfg.LocalFallbackRatio = DefaultRateLimitFallbackRatio
	}
	if cfg.SysKeyDefault.Limit <= 0 {
		cfg.SysKeyDefault = RateLimitBucket{Limit: 600, Window: time.Minute, Burst: 120}
	} else if cfg.SysKeyDefault.Window <= 0 {
		cfg.SysKeyDefault.Window = time.Minute
	}
	if cfg.SysKeyDefault.Burst <= 0 {
		cfg.SysKeyDefault.Burst = cfg.SysKeyDefault.Limit
	}

	defaults := DefaultRateLimitRules()
	if len(cfg.Rules) == 0 {
		cfg.Rules = defaults
		return
	}
	indexByKey := make(map[string]int, len(defaults))
	merged := make([]RateLimitRule, 0, len(defaults)+len(cfg.Rules))
	for i, rule := range defaults {
		key := strings.ToUpper(rule.Method) + " " + rule.Path
		indexByKey[key] = i
		merged = append(merged, rule)
	}
	for _, custom := range cfg.Rules {
		normalized := normalizeRateLimitRule(custom)
		if normalized.Method == "" || normalized.Path == "" {
			continue
		}
		key := normalized.Method + " " + normalized.Path
		if idx, exists := indexByKey[key]; exists {
			if normalized.Scope == "" {
				normalized.Scope = merged[idx].Scope
			}
			merged[idx] = normalized
			continue
		}
		indexByKey[key] = len(merged)
		merged = append(merged, normalized)
	}
	cfg.Rules = merged
}

// normalizeRateLimitRule 规整单条限流规则的方法名、路径与未填窗口的默认值。
func normalizeRateLimitRule(rule RateLimitRule) RateLimitRule {
	rule.Method = strings.ToUpper(strings.TrimSpace(rule.Method))
	rule.Path = strings.TrimSpace(rule.Path)
	rule.Scope = strings.TrimSpace(rule.Scope)
	for dim, bucket := range rule.Dimensions {
		if bucket.Window <= 0 {
			bucket.Window = time.Minute
		}
		if bucket.Burst <= 0 {
			bucket.Burst = bucket.Limit
		}
		rule.Dimensions[dim] = bucket
	}
	if rule.SysKey != nil {
		b := *rule.SysKey
		if b.Window <= 0 {
			b.Window = time.Minute
		}
		if b.Burst <= 0 {
			b.Burst = b.Limit
		}
		rule.SysKey = &b
	}
	return rule
}

// bucketPerMin 构造按分钟窗口计数的限流桶快捷定义。
func bucketPerMin(limit, burst int) RateLimitBucket {
	return RateLimitBucket{Limit: limit, Window: time.Minute, Burst: burst}
}

// bucketPtr 返回限流桶指针供规则的可选 sysKey 独立额度使用。
func bucketPtr(limit, burst int) *RateLimitBucket {
	b := bucketPerMin(limit, burst)
	return &b
}

// DefaultRateLimitRules 返回首批覆盖管理端与用户端 23 条关键路由的安全默认限流规则表。
func DefaultRateLimitRules() []RateLimitRule {
	return []RateLimitRule{
		{Method: "POST", Path: "/admin/v1/auth/login", Scope: "admin_login", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(10, 5)}},
		{Method: "POST", Path: "/admin/v1/auth/login/totp", Scope: "admin_login_totp", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(10, 5)}},
		{Method: "POST", Path: "/admin/v1/batch/query", Scope: "admin_batch", Dimensions: map[string]RateLimitBucket{"admin": bucketPerMin(120, 30), "ip": bucketPerMin(180, 40)}},
		{Method: "POST", Path: "/api/v1/captcha/slide", Scope: "captcha_create", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(30, 10), "device": bucketPerMin(20, 6)}, SysKey: bucketPtr(600, 120)},
		{Method: "POST", Path: "/api/v1/captcha/slide/verify", Scope: "captcha_verify", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(30, 10), "device": bucketPerMin(20, 6)}, SysKey: bucketPtr(600, 120)},
		{Method: "POST", Path: "/api/v1/users", Scope: "user_register", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(10, 5), "device": bucketPerMin(6, 3)}, SysKey: bucketPtr(300, 60)},
		{Method: "POST", Path: "/api/v1/users/login", Scope: "user_login", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(20, 8), "device": bucketPerMin(12, 5)}, SysKey: bucketPtr(600, 120)},
		{Method: "POST", Path: "/api/v1/users/login/phone", Scope: "user_login_phone", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(20, 8), "device": bucketPerMin(12, 5), "phone": bucketPerMin(10, 5)}, SysKey: bucketPtr(600, 120)},
		{Method: "POST", Path: "/api/v1/users/login/email", Scope: "user_login_email", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(20, 8), "device": bucketPerMin(12, 5), "email": bucketPerMin(10, 5)}, SysKey: bucketPtr(600, 120)},
		{Method: "POST", Path: "/api/v1/users/token/refresh", Scope: "token_refresh", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(60, 20), "device": bucketPerMin(30, 10)}, SysKey: bucketPtr(600, 120)},
		{Method: "POST", Path: "/api/v1/auth/oauth/authorize", Scope: "oauth_authorize", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(30, 10), "device": bucketPerMin(20, 6)}, SysKey: bucketPtr(600, 120)},
		{Method: "POST", Path: "/api/v1/auth/oauth/callback", Scope: "oauth_callback", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(30, 10), "device": bucketPerMin(20, 6)}, SysKey: bucketPtr(600, 120)},
		{Method: "POST", Path: "/api/v1/auth/oauth/miniapp/login", Scope: "oauth_miniapp", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(30, 10), "device": bucketPerMin(20, 6)}, SysKey: bucketPtr(600, 120)},
		{Method: "POST", Path: "/api/v1/sms/send", Scope: "sms_send", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(10, 4), "device": bucketPerMin(6, 3), "product": bucketPerMin(600, 120), "phone": bucketPerMin(3, 2)}, SysKey: bucketPtr(300, 60)},
		{Method: "POST", Path: "/api/v1/email/send", Scope: "email_send", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(10, 4), "device": bucketPerMin(6, 3), "product": bucketPerMin(600, 120), "email": bucketPerMin(3, 2)}, SysKey: bucketPtr(300, 60)},
		{Method: "POST", Path: "/api/v1/events/report", Scope: "event_report", Dimensions: map[string]RateLimitBucket{"ip": bucketPerMin(120, 40), "device": bucketPerMin(60, 20)}, SysKey: bucketPtr(1200, 240)},
		{Method: "POST", Path: "/api/v1/batch/query", Scope: "api_batch", Dimensions: map[string]RateLimitBucket{"user": bucketPerMin(60, 20), "ip": bucketPerMin(90, 30)}, SysKey: bucketPtr(600, 120)},
		{Method: "POST", Path: "/api/v1/coupons/:id/claim", Scope: "coupon_claim", Dimensions: map[string]RateLimitBucket{"user": bucketPerMin(10, 5), "ip": bucketPerMin(30, 10)}, SysKey: bucketPtr(300, 60)},
		{Method: "POST", Path: "/api/v1/coupons/redeem", Scope: "coupon_redeem", Dimensions: map[string]RateLimitBucket{"user": bucketPerMin(10, 4), "ip": bucketPerMin(20, 6)}, SysKey: bucketPtr(300, 60)},
		{Method: "POST", Path: "/api/v1/orders/preview", Scope: "order_preview", Dimensions: map[string]RateLimitBucket{"user": bucketPerMin(30, 10), "ip": bucketPerMin(60, 20)}, SysKey: bucketPtr(600, 120)},
		{Method: "POST", Path: "/api/v1/orders", Scope: "order_create", Dimensions: map[string]RateLimitBucket{"user": bucketPerMin(15, 5), "ip": bucketPerMin(30, 10)}, SysKey: bucketPtr(600, 120)},
		{Method: "POST", Path: "/api/v1/orders/pay/initiate", Scope: "order_pay_init", Dimensions: map[string]RateLimitBucket{"user": bucketPerMin(15, 5), "ip": bucketPerMin(30, 10)}, SysKey: bucketPtr(600, 120)},
		{Method: "POST", Path: "/api/v1/orders/pay/coupon", Scope: "order_pay_coupon", Dimensions: map[string]RateLimitBucket{"user": bucketPerMin(10, 4), "ip": bucketPerMin(20, 6)}, SysKey: bucketPtr(300, 60)},
		{Method: "POST", Path: "/api/v1/orders/pay/sync", Scope: "order_pay_sync", Dimensions: map[string]RateLimitBucket{"user": bucketPerMin(20, 6), "ip": bucketPerMin(40, 12)}, SysKey: bucketPtr(600, 120)},
	}
}
