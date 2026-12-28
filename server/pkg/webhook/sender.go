// Package webhook 提供带连接池复用、禁重定向、SSRF 内网拦截、HMAC-SHA256 签名与防假 200 响应校验的外部异步 HTTP 回调发信能力。
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const (
	// DefaultTimeout 表示单次外部 HTTP 回调请求的最大允许超时时长（5 秒）。
	DefaultTimeout = 5 * time.Second
	maxBodyBytes   = 64 * 1024
)

var (
	// ErrBlockedTarget 表示目标回调地址指向受禁止的内网、环回或链路本地 IP（SSRF 拦截）。
	ErrBlockedTarget = errors.New("webhook target ip is blocked by ssrf guard")
	// ErrRedirectDisallowed 表示外部回调响应了 30x 重定向，为防止绕过 SSRF 校验已拒绝跟随。
	ErrRedirectDisallowed = errors.New("webhook redirect is disallowed")

	safeHTTPClient = &http.Client{
		Transport:     newPooledTransport(false),
		CheckRedirect: disallowRedirect,
	}
	privateAllowedHTTPClient = &http.Client{
		Transport:     newPooledTransport(true),
		CheckRedirect: disallowRedirect,
	}
)

// DeliverRequest 描述单次外部 Webhook POST 发信参数。
type DeliverRequest struct {
	URL                 string
	SignSecret          string
	Payload             map[string]any
	Timeout             time.Duration
	AllowPrivateNetwork bool
}

// DeliverResult 描述单次外部 Webhook POST 的响应判定结果与对方回传的 JSON 数据集。
type DeliverResult struct {
	Succeeded    bool
	HTTPCode     int
	ErrorMessage string
	ResponseData map[string]any
	CallbackData map[string]any
}

// ValidateURL 校验外部回调地址协议与主机合法性；当 allowPrivate 为 false 时同步拦截明文内网/环回主机。
func ValidateURL(raw string, allowPrivate bool) error {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) > 500 {
		return fmt.Errorf("回调地址长度不能超过 500 个字符")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("回调地址必须为合法的 http 或 https URL")
	}
	if allowPrivate {
		return nil
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".internal") {
		return fmt.Errorf("回调地址不允许指向本地或内网保留域名")
	}
	if ip, parseErr := netip.ParseAddr(host); parseErr == nil && isBlockedAddr(ip) {
		return fmt.Errorf("回调地址不允许指向环回、私网或云元数据 IP")
	}
	return nil
}

// Deliver 向目标地址发起带 JSON 载荷与可选 HMAC-SHA256 签名的 HTTP POST 回调，并严格校验成功响应格式。
func Deliver(ctx context.Context, req DeliverRequest) DeliverResult {
	timeout := req.Timeout
	if timeout <= 0 || timeout > DefaultTimeout {
		timeout = DefaultTimeout
	}
	if err := ValidateURL(req.URL, req.AllowPrivateNetwork); err != nil {
		return DeliverResult{ErrorMessage: fmt.Sprintf("invalid url: %v", err)}
	}
	rawBody, err := json.Marshal(req.Payload)
	if err != nil {
		return DeliverResult{ErrorMessage: fmt.Sprintf("marshal payload: %v", err)}
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(callCtx, http.MethodPost, req.URL, bytes.NewReader(rawBody))
	if err != nil {
		return DeliverResult{ErrorMessage: fmt.Sprintf("build request: %v", err)}
	}
	httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
	if strings.TrimSpace(req.SignSecret) != "" {
		httpReq.Header.Set("X-Callback-Signature", signHMACSHA256(req.SignSecret, rawBody))
	}

	client := safeHTTPClient
	if req.AllowPrivateNetwork {
		client = privateAllowedHTTPClient
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return DeliverResult{ErrorMessage: fmt.Sprintf("http post failed: %v", err)}
	}
	defer func() { _ = resp.Body.Close() }()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	trimmed := strings.TrimSpace(string(respBytes))
	if resp.StatusCode != http.StatusOK {
		return DeliverResult{
			HTTPCode:     resp.StatusCode,
			ErrorMessage: fmt.Sprintf("non-200 status %d: %s", resp.StatusCode, truncateText(trimmed, 300)),
		}
	}
	return parseSuccessResponse(resp.StatusCode, trimmed)
}

// newPooledTransport 构造复用 Keep-Alive 连接池的独立 Transport，并在拨号前对解析出的全部 IP 执行 SSRF 拦截。
func newPooledTransport(allowPrivate bool) *http.Transport {
	dialer := &net.Dialer{
		Timeout:   3 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return &http.Transport{
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   3 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if allowPrivate {
				return dialer.DialContext(ctx, network, addr)
			}
			return dialSafeTarget(ctx, dialer, network, addr)
		},
	}
}

// dialSafeTarget 在真正建立 TCP 连接前解析目标域名全部 IP，仅允许拨号公网单播地址。
func dialSafeTarget(ctx context.Context, dialer *net.Dialer, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		if isBlockedAddr(ip) {
			return nil, fmt.Errorf("%w: %s", ErrBlockedTarget, ip.String())
		}
	}
	var lastErr error
	for _, ip := range ips {
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("%w: no usable ip", ErrBlockedTarget)
}

// isBlockedAddr 判断目标 IP 是否属于环回、私网、链路本地、未指定或组播等禁止外部回调访问的地址段。
func isBlockedAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	return !ip.IsValid() ||
		ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
}

// disallowRedirect 拒绝跟随任何 HTTP 30x 跳转，防止外部回调借重定向穿透至内网服务。
func disallowRedirect(_ *http.Request, _ []*http.Request) error {
	return ErrRedirectDisallowed
}

// signHMACSHA256 使用共享密钥对回调请求体计算十六进制 HMAC-SHA256 摘要。
func signHMACSHA256(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// parseSuccessResponse 严格校验 HTTP 200 响应体是否为 "SUCCESS" 或包含 code==0 的 JSON 对象，防假 200 误判。
func parseSuccessResponse(httpCode int, body string) DeliverResult {
	if strings.EqualFold(body, "SUCCESS") {
		return DeliverResult{
			Succeeded:    true,
			HTTPCode:     httpCode,
			ResponseData: map[string]any{"raw": body},
		}
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		return DeliverResult{
			HTTPCode:     httpCode,
			ErrorMessage: fmt.Sprintf("unexpected 200 body: %s", truncateText(body, 300)),
		}
	}
	if !isZeroCode(parsed["code"]) {
		return DeliverResult{
			HTTPCode:     httpCode,
			ResponseData: parsed,
			ErrorMessage: fmt.Sprintf("callback business code not 0: %s", truncateText(body, 300)),
		}
	}
	var callbackData map[string]any
	if dataObj, ok := parsed["data"].(map[string]any); ok && len(dataObj) > 0 {
		callbackData = dataObj
	}
	return DeliverResult{
		Succeeded:    true,
		HTTPCode:     httpCode,
		ResponseData: parsed,
		CallbackData: callbackData,
	}
}

// isZeroCode 判断 JSON 响应中的 code 字段是否为数值 0 或字符串 "0" / "OK" / "SUCCESS"。
func isZeroCode(raw any) bool {
	switch v := raw.(type) {
	case float64:
		return v == 0
	case string:
		s := strings.ToUpper(strings.TrimSpace(v))
		return s == "0" || s == "OK" || s == "SUCCESS"
	default:
		return false
	}
}

// truncateText 按最大字符数截断响应摘要文本，防止错误日志或数据库字段溢出。
func truncateText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
