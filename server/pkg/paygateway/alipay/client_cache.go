// Package alipay 实现支付宝支付与退款网关驱动（兼容普通公钥/公钥证书双模式与 4 种交易端形态）。
package alipay

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	sdk "github.com/smartwalle/alipay/v3"
	sharedmodel "project.com/model"
	"project.com/pkg/paygateway"
)

// ClientCache 按收单账号凭证指纹缓存已初始化的支付宝 SDK 客户端，避免每次请求重复解析私钥与证书。
type ClientCache struct {
	mu      sync.RWMutex
	clients map[string]*sdk.Client
}

// NewClientCache 创建线程安全的支付宝 SDK 客户端缓存池。
func NewClientCache() *ClientCache {
	return &ClientCache{clients: make(map[string]*sdk.Client)}
}

// GetOrBuild 按收单账号凭证获取或构建支付宝 SDK 客户端（自动支持普通公钥与公钥证书双模式）。
func (c *ClientCache) GetOrBuild(creds *paygateway.AccountCredentials) (*sdk.Client, error) {
	if creds == nil {
		return nil, errors.New("alipay credentials are required")
	}
	if strings.TrimSpace(creds.AppID) == "" || strings.TrimSpace(creds.PrivateKey) == "" {
		return nil, errors.New("alipay app_id and private_key are required")
	}
	fp := credentialsFingerprint(creds)
	c.mu.RLock()
	if cached, ok := c.clients[fp]; ok {
		c.mu.RUnlock()
		return cached, nil
	}
	c.mu.RUnlock()

	client, err := buildSDKClient(creds)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if len(c.clients) > 128 {
		c.clients = make(map[string]*sdk.Client)
	}
	c.clients[fp] = client
	c.mu.Unlock()
	return client, nil
}

// buildSDKClient 根据签名模式与沙箱开关初始化底层 smartwalle/alipay/v3 客户端（强制配置 8 秒 HTTP 超时）并加载公钥或证书链。
func buildSDKClient(creds *paygateway.AccountCredentials) (*sdk.Client, error) {
	isProduction := !creds.IsSandbox
	httpClient := &http.Client{Timeout: 8 * time.Second}
	client, err := sdk.New(strings.TrimSpace(creds.AppID), strings.TrimSpace(creds.PrivateKey), isProduction, sdk.WithHTTPClient(httpClient))
	if err != nil {
		return nil, fmt.Errorf("init alipay client: %w", err)
	}
	ali := creds.Alipay
	if ali == nil {
		ali = &paygateway.AlipayCredentials{}
	}
	switch creds.SignMode {
	case sharedmodel.PaymentSignModeCert:
		if err = client.LoadAppCertPublicKey(strings.TrimSpace(ali.AppCert)); err != nil {
			return nil, fmt.Errorf("load alipay app cert: %w", err)
		}
		if err = client.LoadAliPayRootCert(strings.TrimSpace(ali.RootCert)); err != nil {
			return nil, fmt.Errorf("load alipay root cert: %w", err)
		}
		if err = client.LoadAliPayPublicCert(strings.TrimSpace(ali.PublicCert)); err != nil {
			return nil, fmt.Errorf("load alipay public cert: %w", err)
		}
	default:
		if strings.TrimSpace(ali.PublicKey) != "" {
			if err = client.LoadAliPayPublicKey(strings.TrimSpace(ali.PublicKey)); err != nil {
				return nil, fmt.Errorf("load alipay public key: %w", err)
			}
		}
	}
	return client, nil
}

// credentialsFingerprint 计算收单账号关键凭证的 SHA-256 指纹，确保后台变更密钥后自动切换新客户端。
func credentialsFingerprint(creds *paygateway.AccountCredentials) string {
	ali := creds.Alipay
	if ali == nil {
		ali = &paygateway.AlipayCredentials{}
	}
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%d|%s|%d|%t|%s|%s|%s|%s|%s",
		creds.AccountID,
		strings.TrimSpace(creds.AppID),
		creds.SignMode,
		creds.IsSandbox,
		strings.TrimSpace(creds.PrivateKey),
		strings.TrimSpace(ali.PublicKey),
		strings.TrimSpace(ali.AppCert),
		strings.TrimSpace(ali.PublicCert),
		strings.TrimSpace(ali.RootCert),
	)
	return hex.EncodeToString(h.Sum(nil))
}
