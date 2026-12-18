package httpx

import "context"

type (
	batchSubCtxKey          struct{}
	verifiedPrincipalCtxKey struct{}
	verifiedProductCtxKey   struct{}
)

type verifiedPrincipalEntry struct {
	authHeader string
	principal  any
}

type verifiedProductEntry struct {
	productKey string
	product    any
}

// WithBatchSubRequest 在进程内子请求的 context 中写入内部标记（外部 HTTP Header 无法伪造），供访问日志区分聚合子请求。
func WithBatchSubRequest(ctx context.Context) context.Context {
	return context.WithValue(ctx, batchSubCtxKey{}, true)
}

// IsBatchSubRequest 判断当前请求是否为聚合查询引擎在进程内派生的内存子请求。
func IsBatchSubRequest(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	flag, ok := ctx.Value(batchSubCtxKey{}).(bool)
	return ok && flag
}

// WithVerifiedPrincipal 将外层请求已查库验证过的认证主体与原始 Authorization 头绑定写入 context，供同批次子请求零查库复用。
func WithVerifiedPrincipal(ctx context.Context, authHeader string, principal any) context.Context {
	if authHeader == "" || principal == nil {
		return ctx
	}
	return context.WithValue(ctx, verifiedPrincipalCtxKey{}, verifiedPrincipalEntry{
		authHeader: authHeader,
		principal:  principal,
	})
}

// VerifiedPrincipal 读取外层请求已验证过的认证主体；仅当子请求携带的 Authorization 头完全一致时才命中返回。
func VerifiedPrincipal(ctx context.Context, authHeader string) (any, bool) {
	if ctx == nil || authHeader == "" {
		return nil, false
	}
	entry, ok := ctx.Value(verifiedPrincipalCtxKey{}).(verifiedPrincipalEntry)
	if !ok || entry.authHeader != authHeader || entry.principal == nil {
		return nil, false
	}
	return entry.principal, true
}

// WithVerifiedProduct 将外层请求已校验就绪的产品上下文与 X-Product-Key 绑定写入 context，供同产品子请求零网络开销复用。
func WithVerifiedProduct(ctx context.Context, productKey string, product any) context.Context {
	if productKey == "" || product == nil {
		return ctx
	}
	return context.WithValue(ctx, verifiedProductCtxKey{}, verifiedProductEntry{
		productKey: productKey,
		product:    product,
	})
}

// VerifiedProduct 读取外层请求已验证的产品上下文；仅当子请求的 X-Product-Key 与外层一致时命中（子项切换其他产品时自动走正常解析）。
func VerifiedProduct(ctx context.Context, productKey string) (any, bool) {
	if ctx == nil || productKey == "" {
		return nil, false
	}
	entry, ok := ctx.Value(verifiedProductCtxKey{}).(verifiedProductEntry)
	if !ok || entry.productKey != productKey || entry.product == nil {
		return nil, false
	}
	return entry.product, true
}
