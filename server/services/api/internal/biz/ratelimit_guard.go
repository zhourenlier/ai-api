package biz

import (
	"context"
	"fmt"
	"log/slog"

	"project.com/conf"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
	"project.com/services/api/model"
)

// IdentityRateGuard 封装业务层在解密并归一化手机号/邮箱后执行的补充维度限流判定。
type IdentityRateGuard struct {
	cfg     conf.RateLimit
	limiter redisx.RateLimiter
	metrics *observability.Metrics
	logger  *slog.Logger
}

// NewIdentityRateGuard 创建供短信、邮件与验证码登录用例复用的身份标识维度限流守卫。
func NewIdentityRateGuard(
	config *conf.Configs,
	limiter redisx.RateLimiter,
	metrics *observability.Metrics,
	logger *slog.Logger,
) *IdentityRateGuard {
	var cfg conf.RateLimit
	if config != nil {
		cfg = config.RateLimit
	}
	return &IdentityRateGuard{
		cfg:     cfg,
		limiter: limiter,
		metrics: metrics,
		logger:  logger,
	}
}

// Check 按作用域与维度（phone / email）校验归一化标识（ID 内由 keys.RateLimit 自动 SHA-256 摘要，不存明文 PII）。
// internalCall 为 true（sysKey 内部代调）时跳过公网手机号/邮箱桶（外层中间件已执行 syskey 独立额度）。
func (g *IdentityRateGuard) Check(ctx context.Context, productID int, scope, dimension, rawID string, internalCall bool) error {
	if g == nil || internalCall || !g.cfg.IsEnabled() || g.limiter == nil || rawID == "" {
		return nil
	}
	bucket, ok := g.cfg.DimensionBucket(scope, dimension)
	if !ok {
		return nil
	}
	id := fmt.Sprintf("%d:%s", productID, rawID)
	decision, err := g.limiter.Allow(ctx, redisx.RateRule{
		Scope:  scope,
		Limit:  bucket.Limit,
		Window: bucket.Window,
		Burst:  bucket.EffectiveBurst(),
	}, dimension, id)
	if err != nil || decision.Allowed {
		g.metrics.Increment(observability.RateLimitAllowed)
		return nil
	}
	retryAfter := decision.RetryAfterSeconds()
	if g.cfg.DryRun {
		g.metrics.Increment(observability.RateLimitDryRunWouldBlock)
		if g.logger != nil {
			g.logger.Warn("rate limit dry-run would block identity dimension",
				"scope", scope,
				"dimension", dimension,
				"product_id", productID,
				"retry_after_s", retryAfter,
				"degraded", decision.Degraded,
			)
		}
		return nil
	}
	g.metrics.Increment(observability.RateLimitBlocked)
	return model.NewRateLimitError("RATE_LIMITED", "操作过于频繁，请稍后重试", retryAfter)
}
