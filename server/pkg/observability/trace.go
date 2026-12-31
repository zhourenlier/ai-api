package observability

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
)

// TraceparentHeader 是 W3C Trace Context 标准请求/响应及消息透传头名称。
const TraceparentHeader = "traceparent"

type traceCtxKey struct{}

// TraceContext 表示 W3C Trace Context 中的核心链路标识（32 位 hex TraceID 与 16 位 hex SpanID）。
type TraceContext struct {
	TraceID string
	SpanID  string
	Flags   string
}

// Format 将链路上下文格式化为标准 W3C traceparent 头（00-<trace_id>-<span_id>-<flags>）。
func (t TraceContext) Format() string {
	if t.TraceID == "" || t.SpanID == "" {
		return ""
	}
	flags := t.Flags
	if len(flags) != 2 {
		flags = "01"
	}
	return "00-" + t.TraceID + "-" + t.SpanID + "-" + flags
}

// WithTraceContext 将链路上下文存入标准 context（使用包私有键类型避免字符串键冲突）。
func WithTraceContext(ctx context.Context, tc TraceContext) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, traceCtxKey{}, tc)
}

// TraceContextFromContext 从 context 中提取 W3C 链路上下文，未注入时返回零值与 false。
func TraceContextFromContext(ctx context.Context) (TraceContext, bool) {
	if ctx == nil {
		return TraceContext{}, false
	}
	tc, ok := ctx.Value(traceCtxKey{}).(TraceContext)
	if !ok || tc.TraceID == "" {
		return TraceContext{}, false
	}
	return tc, true
}

// TraceIDFromContext 提取当前上下文中的 32 位 hex trace_id，不存在时返回空串。
func TraceIDFromContext(ctx context.Context) string {
	if tc, ok := TraceContextFromContext(ctx); ok {
		return tc.TraceID
	}
	return ""
}

// TraceparentFromContext 提取并格式化当前上下文的 W3C traceparent 字符串，便于向 MQ 或下游透传。
func TraceparentFromContext(ctx context.Context) string {
	if tc, ok := TraceContextFromContext(ctx); ok {
		return tc.Format()
	}
	return ""
}

// ParseOrGenerateTraceparent 解析上游传入的 W3C traceparent；合法时继承 trace_id 并派生新 span_id，否则生成全新链路。
func ParseOrGenerateTraceparent(raw string) TraceContext {
	if parsed, ok := ParseTraceparent(raw); ok {
		return TraceContext{
			TraceID: parsed.TraceID,
			SpanID:  newRandomHex(8),
			Flags:   parsed.Flags,
		}
	}
	return TraceContext{
		TraceID: newRandomHex(16),
		SpanID:  newRandomHex(8),
		Flags:   "01",
	}
}

// ParseTraceparent 严格解析标准 W3C traceparent（version-traceid-spanid-flags），非法格式或全零 ID 返回 false。
func ParseTraceparent(raw string) (TraceContext, bool) {
	parts := strings.Split(strings.TrimSpace(raw), "-")
	if len(parts) < 4 {
		return TraceContext{}, false
	}
	version := strings.ToLower(parts[0])
	traceID := strings.ToLower(parts[1])
	spanID := strings.ToLower(parts[2])
	flags := strings.ToLower(parts[3])
	if len(version) != 2 || version == "ff" || !isValidHex(version) {
		return TraceContext{}, false
	}
	if len(traceID) != 32 || !isValidHex(traceID) || isAllZero(traceID) {
		return TraceContext{}, false
	}
	if len(spanID) != 16 || !isValidHex(spanID) || isAllZero(spanID) {
		return TraceContext{}, false
	}
	if len(flags) != 2 || !isValidHex(flags) {
		return TraceContext{}, false
	}
	return TraceContext{TraceID: traceID, SpanID: spanID, Flags: flags}, true
}

// isValidHex 检查字符串是否全部由小写十六进制字符组成。
func isValidHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// isAllZero 检查字符串是否全为 '0'（W3C 规范禁止全零 trace-id 与 parent-id）。
func isAllZero(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '0' {
			return false
		}
	}
	return true
}

// newRandomHex 生成指定字节数的高熵小写十六进制随机串。
func newRandomHex(byteLen int) string {
	buf := make([]byte, byteLen)
	if _, err := rand.Read(buf); err != nil {
		return strings.Repeat("1", byteLen*2)
	}
	return hex.EncodeToString(buf)
}
