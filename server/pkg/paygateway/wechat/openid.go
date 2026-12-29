package wechat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const openIDHTTPTimeout = 5 * time.Second

// ExchangeMPOpenID 使用微信公众号网页静默授权 code 换取当前服务号下的用户 OpenID。
func ExchangeMPOpenID(ctx context.Context, appID, appSecret, code string) (string, error) {
	if strings.TrimSpace(appID) == "" || strings.TrimSpace(appSecret) == "" || strings.TrimSpace(code) == "" {
		return "", errors.New("wechat mp appid, secret and code are required")
	}
	endpoint := fmt.Sprintf(
		"https://api.weixin.qq.com/sns/oauth2/access_token?appid=%s&secret=%s&code=%s&grant_type=authorization_code",
		url.QueryEscape(strings.TrimSpace(appID)),
		url.QueryEscape(strings.TrimSpace(appSecret)),
		url.QueryEscape(strings.TrimSpace(code)),
	)
	return fetchWechatOpenID(ctx, endpoint)
}

// ExchangeMiniAppOpenID 使用微信小程序 wx.login() 获取的临时 code 换取小程序用户 OpenID。
func ExchangeMiniAppOpenID(ctx context.Context, appID, appSecret, code string) (string, error) {
	if strings.TrimSpace(appID) == "" || strings.TrimSpace(appSecret) == "" || strings.TrimSpace(code) == "" {
		return "", errors.New("wechat miniapp appid, secret and code are required")
	}
	endpoint := fmt.Sprintf(
		"https://api.weixin.qq.com/sns/jscode2session?appid=%s&secret=%s&js_code=%s&grant_type=authorization_code",
		url.QueryEscape(strings.TrimSpace(appID)),
		url.QueryEscape(strings.TrimSpace(appSecret)),
		url.QueryEscape(strings.TrimSpace(code)),
	)
	return fetchWechatOpenID(ctx, endpoint)
}

// fetchWechatOpenID 向微信公众平台发起 5 秒硬超时 HTTPS GET 请求并解析 openid 字段。
func fetchWechatOpenID(ctx context.Context, endpoint string) (string, error) {
	rpcCtx, cancel := context.WithTimeout(ctx, openIDHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(rpcCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: openIDHTTPTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("exchange wechat openid rpc: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", err
	}
	var payload struct {
		OpenID  string `json:"openid"`
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err = json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("unmarshal wechat openid response: %w", err)
	}
	if payload.ErrCode != 0 {
		return "", fmt.Errorf("wechat openid error (%d): %s", payload.ErrCode, payload.ErrMsg)
	}
	if strings.TrimSpace(payload.OpenID) == "" {
		return "", errors.New("wechat returned empty openid")
	}
	return strings.TrimSpace(payload.OpenID), nil
}
