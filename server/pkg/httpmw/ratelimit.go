package httpmw

import (
	"log/slog"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	"project.com/pkg/httpx"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
)

// RateLimitMiddlewareOptions 描述限流中间件的可选增强回调（如提取管理端主体的管理员 ID）。
type RateLimitMiddlewareOptions struct {
	AdminIDExtractor func(*gin.Context) int
}

// RateLimitMiddleware 基于平台无关 redisx.RateLimiter 在 CryptoTransport 解密前执行多维度 HTTP 限流。
type RateLimitMiddleware struct {
	cfg              conf.RateLimit
	limiter          redisx.RateLimiter
	metrics          *observability.Metrics
	logger           *slog.Logger
	adminIDExtractor func(*gin.Context) int
}

// NewRateLimitMiddleware 创建默认配置驱动的多维度 HTTP 限流中间件。
func NewRateLimitMiddleware(
	config *conf.Configs,
	limiter redisx.RateLimiter,
	metrics *observability.Metrics,
	logger *slog.Logger,
) *RateLimitMiddleware {
	return NewRateLimitMiddlewareWithOptions(config, limiter, metrics, logger, RateLimitMiddlewareOptions{})
}

// NewRateLimitMiddlewareWithOptions 创建带扩展主体提取器（如管理员 ID）的多维度 HTTP 限流中间件。
func NewRateLimitMiddlewareWithOptions(
	config *conf.Configs,
	limiter redisx.RateLimiter,
	metrics *observability.Metrics,
	logger *slog.Logger,
	opts RateLimitMiddlewareOptions,
) *RateLimitMiddleware {
	var cfg conf.RateLimit
	if config != nil {
		cfg = config.RateLimit
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &RateLimitMiddleware{
		cfg:              cfg,
		limiter:          limiter,
		metrics:          metrics,
		logger:           logger,
		adminIDExtractor: opts.AdminIDExtractor,
	}
}

// Handler 返回标准 Gin 中间件：按 HTTP 方法与路由模板匹配规则，内部 sysKey 走独立高额度桶，超限输出 429 与 Retry-After。
func (m *RateLimitMiddleware) Handler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if m == nil || !m.cfg.IsEnabled() || m.limiter == nil {
			ctx.Next()
			return
		}
		route := ctx.FullPath()
		if route == "" {
			ctx.Next()
			return
		}
		rule, matched := m.cfg.FindRule(ctx.Request.Method, route)
		if !matched || !rule.IsEnabled() {
			ctx.Next()
			return
		}
		if principal, ok := GetUserPrincipal(ctx); ok && principal.Internal && principal.ClientID != "" {
			if !m.enforceSysKey(ctx, rule, principal.ClientID) {
				return
			}
			ctx.Next()
			return
		}
		if !m.enforcePublicDimensions(ctx, rule) {
			return
		}
		ctx.Next()
	}
}

// enforceSysKey 对内部受信任子系统 sysKey 请求执行独立高额度限流，避免与公网 IP/设备共用桶。
func (m *RateLimitMiddleware) enforceSysKey(ctx *gin.Context, rule conf.RateLimitRule, clientID string) bool {
	bucket := m.cfg.SysKeyDefault
	if rule.SysKey != nil {
		bucket = *rule.SysKey
	}
	if bucket.Limit <= 0 || bucket.Window <= 0 {
		m.metrics.Increment(observability.RateLimitAllowed)
		return true
	}
	return m.evaluate(ctx, redisx.RateRule{
		Scope:  rule.Scope,
		Limit:  bucket.Limit,
		Window: bucket.Window,
		Burst:  bucket.EffectiveBurst(),
	}, "syskey", clientID)
}

// enforcePublicDimensions 按从粗到细固定顺序评估公网/已登录请求的全部非请求体维度。
func (m *RateLimitMiddleware) enforcePublicDimensions(ctx *gin.Context, rule conf.RateLimitRule) bool {
	orderedDims := []string{"global", "product", "ip", "device", "user", "admin"}
	minRemaining := -1
	for _, dim := range orderedDims {
		bucket, ok := rule.Dimensions[dim]
		if !ok || bucket.Limit <= 0 || bucket.Window <= 0 {
			continue
		}
		id := m.resolveDimensionID(ctx, dim)
		if id == "" {
			continue
		}
		allowed, remaining := m.evaluateWithRemaining(ctx, redisx.RateRule{
			Scope:  rule.Scope,
			Limit:  bucket.Limit,
			Window: bucket.Window,
			Burst:  bucket.EffectiveBurst(),
		}, dim, id)
		if !allowed {
			return false
		}
		if minRemaining < 0 || remaining < minRemaining {
			minRemaining = remaining
		}
	}
	if minRemaining >= 0 {
		ctx.Header("X-RateLimit-Remaining", strconv.Itoa(minRemaining))
	}
	return true
}

// evaluate 执行单维度限流判定并返回是否允许放行。
func (m *RateLimitMiddleware) evaluate(ctx *gin.Context, rule redisx.RateRule, dimension, id string) bool {
	allowed, remaining := m.evaluateWithRemaining(ctx, rule, dimension, id)
	if allowed {
		ctx.Header("X-RateLimit-Remaining", strconv.Itoa(remaining))
	}
	return allowed
}

// evaluateWithRemaining 调用限流器并按 dry_run 配置决定是仅记录观察指标还是返回 429 拦截。
func (m *RateLimitMiddleware) evaluateWithRemaining(ctx *gin.Context, rule redisx.RateRule, dimension, id string) (bool, int) {
	decision, err := m.limiter.Allow(ctx.Request.Context(), rule, dimension, id)
	if err != nil {
		m.logger.Warn("rate limiter error ignored", "scope", rule.Scope, "dimension", dimension, "error", err)
		m.metrics.Increment(observability.RateLimitAllowed)
		return true, rule.Limit
	}
	if decision.Allowed {
		m.metrics.Increment(observability.RateLimitAllowed)
		return true, decision.Remaining
	}
	retryAfter := decision.RetryAfterSeconds()
	if m.cfg.DryRun {
		m.metrics.Increment(observability.RateLimitDryRunWouldBlock)
		m.logger.Warn("rate limit dry-run would block",
			"request_id", httpx.RequestID(ctx),
			"scope", rule.Scope,
			"dimension", dimension,
			"route", ctx.FullPath(),
			"retry_after_s", retryAfter,
			"degraded", decision.Degraded,
		)
		return true, 0
	}
	m.metrics.Increment(observability.RateLimitBlocked)
	m.logger.Info("rate limit blocked request",
		"request_id", httpx.RequestID(ctx),
		"scope", rule.Scope,
		"dimension", dimension,
		"route", ctx.FullPath(),
		"retry_after_s", retryAfter,
		"degraded", decision.Degraded,
	)
	httpx.TooManyRequests(ctx, "RATE_LIMITED", "请求过于频繁，请稍后重试", retryAfter)
	ctx.Abort()
	return false, 0
}

// resolveDimensionID 从请求上下文解析指定维度的限流标识；缺失时返回空串表示跳过该维度。
func (m *RateLimitMiddleware) resolveDimensionID(ctx *gin.Context, dimension string) string {
	switch dimension {
	case "global":
		return "all"
	case "product":
		if prod, ok := GetProductContext(ctx); ok && prod.ID > 0 {
			return strconv.Itoa(prod.ID)
		}
		return ""
	case "ip":
		return strings.TrimSpace(ctx.ClientIP())
	case "device":
		return strings.TrimSpace(GetDeviceCode(ctx))
	case "user":
		if principal, ok := GetUserPrincipal(ctx); ok && !principal.Internal && principal.UserID > 0 {
			return strconv.Itoa(principal.UserID)
		}
		return ""
	case "admin":
		if m.adminIDExtractor != nil {
			if adminID := m.adminIDExtractor(ctx); adminID > 0 {
				return strconv.Itoa(adminID)
			}
		}
		return ""
	default:
		return ""
	}
}

// SetTrustedProxies 按配置安全应用 Gin 可信反向代理网段；留空时显式传 nil 禁用信任任何转发头防 IP 伪造。
func SetTrustedProxies(engine *gin.Engine, proxies []string) error {
	cleaned := make([]string, 0, len(proxies))
	for _, item := range proxies {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return engine.SetTrustedProxies(nil)
	}
	return engine.SetTrustedProxies(cleaned)
}
