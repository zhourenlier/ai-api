package batch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
)

var subKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// Executor 负责在进程内存内并发调度多个只读 GET 子请求并汇总为统一响应。
type Executor struct {
	target http.Handler
	cfg    Config
}

// NewExecutor 创建带安全白名单与并发上限约束的聚合查询执行器。
func NewExecutor(target http.Handler, cfg Config) *Executor {
	if cfg.MaxRequests <= 0 {
		cfg.MaxRequests = DefaultMaxRequests
	}
	if cfg.MaxConcurrency <= 0 {
		cfg.MaxConcurrency = DefaultMaxConcurrency
	}
	if cfg.SubRequestTimeout <= 0 {
		cfg.SubRequestTimeout = DefaultSubTimeout
	}
	return &Executor{target: target, cfg: cfg}
}

// Handler 返回标准 Gin 处理器，校验外层请求体后并发执行所有只读子查询。
func (e *Executor) Handler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		var req QueryRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			httpx.Failure(ctx, http.StatusBadRequest, "INVALID_BATCH_REQUEST", "聚合查询请求体格式无效")
			return
		}
		if len(req.Requests) == 0 {
			httpx.Failure(ctx, http.StatusBadRequest, "INVALID_BATCH_REQUEST", "聚合查询 requests 不能为空")
			return
		}
		if len(req.Requests) > e.cfg.MaxRequests {
			httpx.Failure(ctx, http.StatusBadRequest, "BATCH_LIMIT_EXCEEDED", fmt.Sprintf("单次聚合查询最多支持 %d 个子请求", e.cfg.MaxRequests))
			return
		}
		if errMsg := validateSubKeys(req.Requests); errMsg != "" {
			httpx.Failure(ctx, http.StatusBadRequest, "INVALID_BATCH_REQUEST", errMsg)
			return
		}

		results := e.executeAll(ctx, req.Requests)
		httpx.Success(ctx, QueryResponse{Results: results}, "ok")
	}
}

// validateSubKeys 校验每个子查询的 key 非空、格式合法且在同一批次内唯一。
func validateSubKeys(items []SubRequest) string {
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		key := strings.TrimSpace(item.Key)
		if !subKeyPattern.MatchString(key) {
			return fmt.Sprintf("子请求 key %q 格式无效，仅允许字母、数字、下划线、点或短横线且长度 1~64", item.Key)
		}
		if _, dup := seen[key]; dup {
			return fmt.Sprintf("子请求 key %q 重复，同批次内必须唯一", key)
		}
		seen[key] = struct{}{}
	}
	return ""
}

// executeAll 按最大并发度限制并发调度所有子查询，并安全收集按 key 映射的执行结果。
func (e *Executor) executeAll(parentCtx *gin.Context, items []SubRequest) map[string]SubResult {
	results := make(map[string]SubResult, len(items))
	var mu sync.Mutex
	sem := make(chan struct{}, e.cfg.MaxConcurrency)
	var wg sync.WaitGroup

	parentReqID, _ := parentCtx.Get(httpx.RequestIDKey)
	reqIDStr, _ := parentReqID.(string)
	parentClientIP := strings.TrimSpace(parentCtx.ClientIP())
	baseHeaders := extractForwardedHeaders(parentCtx.Request.Header)
	baseCtx := e.buildSubBaseContext(parentCtx)

	for _, item := range items {
		sub := item
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			res := e.executeOne(baseCtx, reqIDStr, parentClientIP, baseHeaders, sub)
			mu.Lock()
			results[strings.TrimSpace(sub.Key)] = res
			mu.Unlock()
		}()
	}
	wg.Wait()
	return results
}

// buildSubBaseContext 为内存子请求打上内部 batch_sub 标记，并透传外层已校验的认证主体与产品上下文避免重复查库。
func (e *Executor) buildSubBaseContext(parentCtx *gin.Context) context.Context {
	baseCtx := httpx.WithBatchSubRequest(parentCtx.Request.Context())
	if e.cfg.PrincipalGinKey != "" {
		if principal, exists := parentCtx.Get(e.cfg.PrincipalGinKey); exists {
			baseCtx = httpx.WithVerifiedPrincipal(baseCtx, parentCtx.GetHeader("Authorization"), principal)
		}
	}
	prodKey := e.cfg.ProductGinKey
	if prodKey == "" {
		prodKey = "product_context"
	}
	if prod, exists := parentCtx.Get(prodKey); exists {
		baseCtx = httpx.WithVerifiedProduct(baseCtx, strings.TrimSpace(parentCtx.GetHeader("X-Product-Key")), prod)
	}
	return baseCtx
}

// executeOne 在独立超时与 Panic 保护下执行单条只读子查询并解析统一响应信封（透传真实来源 IP 防绕过 IP 限流）。
func (e *Executor) executeOne(parentCtx context.Context, parentReqID, parentClientIP string, baseHeaders http.Header, sub SubRequest) (res SubResult) {
	defer func() {
		if r := recover(); r != nil {
			res = SubResult{
				Status:  http.StatusInternalServerError,
				Code:    "INTERNAL_ERROR",
				Message: "子请求执行发生内部异常",
				Data:    json.RawMessage("null"),
			}
		}
	}()

	cleanPath, invalidCode, invalidMsg := e.validatePath(sub.Path)
	if invalidCode != "" {
		return SubResult{
			Status:  http.StatusBadRequest,
			Code:    invalidCode,
			Message: invalidMsg,
			Data:    json.RawMessage("null"),
		}
	}

	fullTarget := buildTargetURL(cleanPath, sub.Query)
	subCtx, cancel := context.WithTimeout(parentCtx, e.cfg.SubRequestTimeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(subCtx, http.MethodGet, fullTarget, nil)
	if err != nil {
		return SubResult{
			Status:  http.StatusBadRequest,
			Code:    "INVALID_BATCH_PATH",
			Message: "子请求路径构造失败",
			Data:    json.RawMessage("null"),
		}
	}
	if parentClientIP != "" {
		httpReq.RemoteAddr = net.JoinHostPort(parentClientIP, "0")
	}
	applySubHeaders(httpReq.Header, baseHeaders, sub.Headers, parentReqID, strings.TrimSpace(sub.Key), e.cfg.AllowSubProductKey)

	recorder := newSubResponseRecorder()
	e.target.ServeHTTP(recorder, httpReq)
	return parseSubResponse(recorder)
}

// validatePath 校验子查询路径合法性，阻断路径穿越、外部 URL、非白名单前缀与递归套娃。
func (e *Executor) validatePath(raw string) (string, string, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !strings.HasPrefix(trimmed, "/") {
		return "", "INVALID_BATCH_PATH", "子请求 path 必须以 / 开头"
	}
	if strings.Contains(trimmed, "://") || strings.Contains(trimmed, "..") || strings.ContainsAny(trimmed, " \t\r\n?#") {
		return "", "INVALID_BATCH_PATH", "子请求 path 包含非法字符或查询串，请将查询参数放入 query 字段"
	}
	cleaned := path.Clean(trimmed)
	if e.cfg.AllowedPrefix != "" && !strings.HasPrefix(cleaned, e.cfg.AllowedPrefix) {
		return "", "BATCH_PATH_FORBIDDEN", fmt.Sprintf("子请求路径必须以 %s 开头", e.cfg.AllowedPrefix)
	}
	for _, forbidden := range e.cfg.ForbiddenPaths {
		if cleaned == forbidden || strings.HasPrefix(cleaned, forbidden+"/") {
			if strings.HasSuffix(forbidden, "/batch/query") {
				return "", "BATCH_RECURSION_FORBIDDEN", "禁止在聚合查询中递归调用聚合查询接口"
			}
			return "", "BATCH_PATH_FORBIDDEN", "禁止在聚合查询中调用该受限路径"
		}
	}
	return cleaned, "", ""
}

// buildTargetURL 将规范化路径与查询参数安全编码为目标请求 URL。
func buildTargetURL(cleanPath string, query map[string]string) string {
	if len(query) == 0 {
		return cleanPath
	}
	values := url.Values{}
	for k, v := range query {
		if strings.TrimSpace(k) != "" {
			values.Set(k, v)
		}
	}
	encoded := values.Encode()
	if encoded == "" {
		return cleanPath
	}
	return cleanPath + "?" + encoded
}

// extractForwardedHeaders 仅从外层请求提取白名单请求头用于子请求透传。
func extractForwardedHeaders(src http.Header) http.Header {
	dst := make(http.Header)
	for _, name := range []string{"Authorization", "X-Product-Key", "X-Device-Code", "X-Device-Os", "Accept-Language", "User-Agent"} {
		if val := src.Get(name); val != "" {
			dst.Set(name, val)
		}
	}
	return dst
}

// applySubHeaders 为子请求写入透传 Header、派生追踪 ID 及受控的产品覆盖 Header。
func applySubHeaders(dst, base http.Header, overrides map[string]string, parentReqID, subKey string, allowSubProductKey bool) {
	for k, vals := range base {
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
	if allowSubProductKey && len(overrides) > 0 {
		for k, v := range overrides {
			if strings.EqualFold(strings.TrimSpace(k), "X-Product-Key") && strings.TrimSpace(v) != "" {
				dst.Set("X-Product-Key", strings.TrimSpace(v))
			}
		}
	}
	if parentReqID != "" {
		dst.Set("X-Request-ID", parentReqID+":"+subKey)
	}
}

// subResponseRecorder 是专用于进程内聚合子请求的轻量 http.ResponseWriter 实现，避免生产代码依赖 net/http/httptest。
type subResponseRecorder struct {
	header http.Header
	body   bytes.Buffer
	code   int
}

// newSubResponseRecorder 创建初始状态码为 200 的子请求响应记录器。
func newSubResponseRecorder() *subResponseRecorder {
	return &subResponseRecorder{
		header: make(http.Header),
		code:   http.StatusOK,
	}
}

// Header 返回子请求响应头集合。
func (r *subResponseRecorder) Header() http.Header {
	return r.header
}

// WriteHeader 记录子请求写入的 HTTP 状态码。
func (r *subResponseRecorder) WriteHeader(statusCode int) {
	r.code = statusCode
}

// Write 将子请求响应体写入内存缓冲区。
func (r *subResponseRecorder) Write(p []byte) (int, error) {
	return r.body.Write(p)
}

type rawEnvelope struct {
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// parseSubResponse 将子路由响应体解析为标准 SubResult，兼容标准响应信封与非 JSON 异常返回。
func parseSubResponse(recorder *subResponseRecorder) SubResult {
	status := recorder.code
	if status == 0 {
		status = http.StatusOK
	}
	body := recorder.body.Bytes()
	var env rawEnvelope
	if err := json.Unmarshal(body, &env); err == nil && env.Code != "" {
		data := env.Data
		if len(data) == 0 {
			data = json.RawMessage("null")
		}
		return SubResult{
			Status:  status,
			Code:    env.Code,
			Message: env.Message,
			Data:    data,
		}
	}
	code := "OK"
	message := http.StatusText(status)
	if status >= http.StatusBadRequest {
		code = "SUB_REQUEST_FAILED"
	}
	return SubResult{
		Status:  status,
		Code:    code,
		Message: message,
		Data:    json.RawMessage("null"),
	}
}
