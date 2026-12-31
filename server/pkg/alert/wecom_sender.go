package alert

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const defaultWeComHost = "qyapi.weixin.qq.com"

// WeComSender 基于 Go 标准库实现企业微信群机器人 Markdown 告警发送器（禁重定向、防凭证泄漏）。
type WeComSender struct {
	webhookURL    string
	allowAnyHost  bool
	client        *http.Client
	location      *time.Location
	mentionedList []string
}

// NewWeComSender 创建企业微信群机器人发送器；非 dev/test 环境强制限定官方 qyapi.weixin.qq.com HTTPS 域名。
func NewWeComSender(webhookURL string, timeout time.Duration, allowAnyHost bool, loc *time.Location, mentioned []string) (*WeComSender, error) {
	trimmed := strings.TrimSpace(webhookURL)
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("invalid wecom webhook url")
	}
	if !allowAnyHost {
		if !strings.EqualFold(parsed.Scheme, "https") || !strings.EqualFold(parsed.Hostname(), defaultWeComHost) {
			return nil, fmt.Errorf("wecom webhook must use https://%s in production", defaultWeComHost)
		}
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	if loc == nil {
		loc = time.FixedZone("Asia/Shanghai", 8*3600)
	}
	return &WeComSender{
		webhookURL:   trimmed,
		allowAnyHost: allowAnyHost,
		client: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		location:      loc,
		mentionedList: mentioned,
	}, nil
}

// Send 将告警格式化为企业微信 Markdown 卡片并推送至群机器人，校验 HTTP 200 与 errcode == 0。
func (s *WeComSender) Send(ctx context.Context, item Alert) error {
	if s == nil {
		return fmt.Errorf("wecom sender is nil")
	}
	payload := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"content": s.formatMarkdown(item),
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.webhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("wecom request failed (%s): %w", SanitizeWebhookURL(s.webhookURL), err)
	}
	defer resp.Body.Close()
	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("wecom webhook status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	var result struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return fmt.Errorf("decode wecom response: %w", err)
	}
	if result.ErrCode != 0 {
		return fmt.Errorf("wecom webhook errcode=%d errmsg=%s", result.ErrCode, result.ErrMsg)
	}
	return nil
}

// formatMarkdown 按企业微信支持的 Markdown 语法组装彩色级别标题、核心摘要与有序字段列表。
func (s *WeComSender) formatMarkdown(item Alert) string {
	color := "comment"
	label := "INFO"
	switch item.Severity {
	case SeverityCritical:
		color = "warning"
		label = "CRITICAL"
	case SeverityWarning:
		color = "warning"
		label = "WARNING"
	}
	ts := item.OccurredAt
	if ts.IsZero() {
		ts = time.Now()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### <font color=\"%s\">[%s]</font> %s\n", color, label, item.Title)
	if item.Env != "" || item.Service != "" {
		fmt.Fprintf(&b, "> **环境**：`%s` | **服务**：`%s`\n", item.Env, item.Service)
	}
	if item.Summary != "" {
		fmt.Fprintf(&b, "> **摘要**：%s\n", item.Summary)
	}
	if len(item.Fields) > 0 {
		keys := make([]string, 0, len(item.Fields))
		for k := range item.Fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, "> **%s**：%s\n", k, item.Fields[k])
		}
	}
	fmt.Fprintf(&b, "> **时间**：%s", ts.In(s.location).Format("2006-01-02 15:04:05"))
	if len(s.mentionedList) > 0 {
		fmt.Fprintf(&b, "\n> **责任人**：%s", strings.Join(s.mentionedList, ", "))
	}
	return b.String()
}
