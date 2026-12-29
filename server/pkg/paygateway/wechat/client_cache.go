// Package wechat 实现基于微信支付 APIv3 协议的统一支付与退款网关驱动（兼容微信支付公钥与平台证书双模式）。
package wechat

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/paygateway"
)

const (
	defaultAPIBaseURL  = "https://api.mch.weixin.qq.com"
	httpTimeout        = 8 * time.Second
	maxCachedMerchants = 128
	platformCertTTL    = 6 * time.Hour
)

type parsedMerchant struct {
	privateKey     *rsa.PrivateKey
	wechatPubKey   *rsa.PublicKey
	wechatPubKeyID string
	platformCerts  map[string]*rsa.PublicKey
	certsFetchedAt time.Time
}

// ClientCache 按商户凭据指纹复用已解析的 RSA 私钥、微信公钥与平台证书，内置有界容量与 8 秒超时。
type ClientCache struct {
	mu         sync.RWMutex
	merchants  map[string]*parsedMerchant
	httpClient *http.Client
	baseURL    string
}

// NewClientCache 创建微信支付 APIv3 凭据缓存与 HTTP 客户端。
func NewClientCache() *ClientCache {
	return &ClientCache{
		merchants: make(map[string]*parsedMerchant),
		httpClient: &http.Client{
			Timeout: httpTimeout,
		},
		baseURL: defaultAPIBaseURL,
	}
}

// SetBaseURL 覆盖微信 APIv3 网关根地址（仅用于单元测试接入本地 httptest 桩服务）。
func (c *ClientCache) SetBaseURL(rawURL string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	trimmed := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if trimmed != "" {
		c.baseURL = trimmed
	}
}

// getMerchant 按账号凭据指纹获取或解析商户私钥与静态验签公钥。
func (c *ClientCache) getMerchant(creds *paygateway.AccountCredentials) (*parsedMerchant, string, error) {
	if creds == nil || creds.Wechat == nil {
		return nil, "", errors.New("wechat credentials are nil")
	}
	wx := creds.Wechat
	if strings.TrimSpace(creds.MchID) == "" || strings.TrimSpace(wx.SerialNo) == "" || strings.TrimSpace(creds.PrivateKey) == "" {
		return nil, "", errors.New("wechat credentials missing mch_id, serial_no or private_key")
	}
	fp := credentialFingerprint(creds)
	c.mu.RLock()
	if m, ok := c.merchants[fp]; ok {
		c.mu.RUnlock()
		return m, fp, nil
	}
	c.mu.RUnlock()

	priv, err := parseRSAPrivateKey(creds.PrivateKey)
	if err != nil {
		return nil, "", fmt.Errorf("parse wechat merchant private key: %w", err)
	}
	m := &parsedMerchant{
		privateKey:     priv,
		wechatPubKeyID: strings.TrimSpace(wx.PublicKeyID),
		platformCerts:  make(map[string]*rsa.PublicKey),
	}
	if strings.TrimSpace(wx.PublicKey) != "" {
		pub, pubErr := parseRSAPublicKey(wx.PublicKey)
		if pubErr != nil {
			return nil, "", fmt.Errorf("parse wechat public key: %w", pubErr)
		}
		m.wechatPubKey = pub
	}
	if strings.TrimSpace(wx.PlatformCert) != "" {
		serial, pub, certErr := parseCertPublicKey(wx.PlatformCert)
		if certErr != nil {
			return nil, "", fmt.Errorf("parse wechat platform cert: %w", certErr)
		}
		m.platformCerts[serial] = pub
		m.certsFetchedAt = time.Now().UTC()
	}

	c.mu.Lock()
	if len(c.merchants) >= maxCachedMerchants {
		c.merchants = make(map[string]*parsedMerchant)
	}
	c.merchants[fp] = m
	c.mu.Unlock()
	return m, fp, nil
}

// resolveVerifyKey 按通知头 Wechatpay-Serial 与账号验签模式定位对应的 RSA 验签公钥（证书模式缺失时自动拉取）。
func (c *ClientCache) resolveVerifyKey(ctx context.Context, creds *paygateway.AccountCredentials, serial string) (*rsa.PublicKey, error) {
	m, _, err := c.getMerchant(creds)
	if err != nil {
		return nil, err
	}
	trimmedSerial := strings.TrimSpace(serial)
	if creds.SignMode == sharedmodel.PaymentSignModePublicKey || strings.HasPrefix(trimmedSerial, "PUB_KEY_ID_") {
		if m.wechatPubKey != nil && (m.wechatPubKeyID == "" || trimmedSerial == "" || m.wechatPubKeyID == trimmedSerial) {
			return m.wechatPubKey, nil
		}
		if m.wechatPubKey != nil {
			return m.wechatPubKey, nil
		}
		return nil, errors.New("wechat public key not configured")
	}

	c.mu.RLock()
	pub := m.platformCerts[trimmedSerial]
	stale := m.certsFetchedAt.IsZero() || time.Since(m.certsFetchedAt) > platformCertTTL
	c.mu.RUnlock()
	if pub != nil {
		return pub, nil
	}
	if !stale && len(m.platformCerts) > 0 {
		// 序列号未命中时尝试刷新一次平台证书
		stale = true
	}
	if stale {
		if refreshErr := c.refreshPlatformCerts(ctx, creds, m); refreshErr == nil {
			c.mu.RLock()
			pub = m.platformCerts[trimmedSerial]
			c.mu.RUnlock()
			if pub != nil {
				return pub, nil
			}
		}
	}
	return nil, fmt.Errorf("wechat platform certificate not found for serial %s", trimmedSerial)
}

// refreshPlatformCerts 调用微信 /v3/certificates 接口拉取并解密最新平台证书列表写入缓存。
func (c *ClientCache) refreshPlatformCerts(ctx context.Context, creds *paygateway.AccountCredentials, m *parsedMerchant) error {
	if creds.Wechat == nil || strings.TrimSpace(creds.Wechat.APIV3Key) == "" {
		return errors.New("wechat api v3 key is empty")
	}
	var resp struct {
		Data []struct {
			SerialNo           string `json:"serial_no"`
			EncryptCertificate struct {
				Nonce          string `json:"nonce"`
				AssociatedData string `json:"associated_data"`
				Ciphertext     string `json:"ciphertext"`
			} `json:"encrypt_certificate"`
		} `json:"data"`
	}
	if err := c.doJSON(ctx, creds, http.MethodGet, "/v3/certificates", nil, &resp); err != nil {
		return err
	}
	next := make(map[string]*rsa.PublicKey, len(resp.Data))
	for _, item := range resp.Data {
		plain, decErr := DecryptAEAD(
			creds.Wechat.APIV3Key,
			item.EncryptCertificate.AssociatedData,
			item.EncryptCertificate.Nonce,
			item.EncryptCertificate.Ciphertext,
		)
		if decErr != nil {
			continue
		}
		serial, pub, parseErr := parseCertPublicKey(string(plain))
		if parseErr != nil {
			continue
		}
		if strings.TrimSpace(item.SerialNo) != "" {
			serial = strings.TrimSpace(item.SerialNo)
		}
		next[serial] = pub
	}
	if len(next) == 0 {
		return errors.New("no valid wechat platform certificates downloaded")
	}
	c.mu.Lock()
	for k, v := range next {
		m.platformCerts[k] = v
	}
	m.certsFetchedAt = time.Now().UTC()
	c.mu.Unlock()
	return nil
}

// doJSON 发送带 WECHATPAY2-SHA256-RSA2048 签名的 APIv3 JSON 请求并解析响应（强制 8 秒硬超时）。
func (c *ClientCache) doJSON(ctx context.Context, creds *paygateway.AccountCredentials, method, path string, reqBody any, out any) error {
	m, _, err := c.getMerchant(creds)
	if err != nil {
		return err
	}
	var bodyBytes []byte
	if reqBody != nil {
		bodyBytes, err = json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal wechat request: %w", err)
		}
	}
	authHeader, err := buildAuthorizationHeader(creds.MchID, creds.Wechat.SerialNo, m.privateKey, method, path, string(bodyBytes))
	if err != nil {
		return fmt.Errorf("sign wechat request: %w", err)
	}
	rpcCtx, cancel := context.WithTimeout(ctx, httpTimeout)
	defer cancel()

	c.mu.RLock()
	baseURL := c.baseURL
	c.mu.RUnlock()

	httpReq, err := http.NewRequestWithContext(rpcCtx, method, baseURL+path, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Authorization", authHeader)
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", "project-wechatpay-v3/1.0")
	if reqBody != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("wechat http rpc: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return fmt.Errorf("read wechat response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(respBytes, &apiErr)
		if apiErr.Code != "" {
			return fmt.Errorf("wechat api error (%d %s): %s", resp.StatusCode, apiErr.Code, apiErr.Message)
		}
		return fmt.Errorf("wechat api http status %d", resp.StatusCode)
	}
	if out != nil && len(bytes.TrimSpace(respBytes)) > 0 {
		if err = json.Unmarshal(respBytes, out); err != nil {
			return fmt.Errorf("unmarshal wechat response: %w", err)
		}
	}
	return nil
}

// buildAuthorizationHeader 按微信 APIv3 规范生成 WECHATPAY2-SHA256-RSA2048 请求头。
func buildAuthorizationHeader(mchID, serialNo string, priv *rsa.PrivateKey, method, canonicalURL, body string) (string, error) {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	nonce, err := randomNonce(16)
	if err != nil {
		return "", err
	}
	message := fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n", method, canonicalURL, ts, nonce, body)
	sig, err := signSHA256WithRSA(priv, message)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(
		`WECHATPAY2-SHA256-RSA2048 mchid="%s",nonce_str="%s",signature="%s",timestamp="%s",serial_no="%s"`,
		strings.TrimSpace(mchID), nonce, sig, ts, strings.TrimSpace(serialNo),
	), nil
}

// SignJSAPIPayload 生成微信内置浏览器 WeixinJSBridge / 小程序 wx.requestPayment 所需的二次签名参数。
func SignJSAPIPayload(priv *rsa.PrivateKey, appID, prepayID string) (map[string]any, error) {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	nonce, err := randomNonce(16)
	if err != nil {
		return nil, err
	}
	pkg := "prepay_id=" + strings.TrimSpace(prepayID)
	msg := fmt.Sprintf("%s\n%s\n%s\n%s\n", strings.TrimSpace(appID), ts, nonce, pkg)
	paySign, err := signSHA256WithRSA(priv, msg)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"appId":     strings.TrimSpace(appID),
		"timeStamp": ts,
		"nonceStr":  nonce,
		"package":   pkg,
		"signType":  "RSA",
		"paySign":   paySign,
	}, nil
}

// SignAppPayload 生成微信原生移动 App OpenSDK 唤起所需的二次签名参数。
func SignAppPayload(priv *rsa.PrivateKey, appID, partnerID, prepayID string) (map[string]any, error) {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	nonce, err := randomNonce(16)
	if err != nil {
		return nil, err
	}
	msg := fmt.Sprintf("%s\n%s\n%s\n%s\n", strings.TrimSpace(appID), ts, nonce, strings.TrimSpace(prepayID))
	sign, err := signSHA256WithRSA(priv, msg)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"appid":     strings.TrimSpace(appID),
		"partnerid": strings.TrimSpace(partnerID),
		"prepayid":  strings.TrimSpace(prepayID),
		"package":   "Sign=WXPay",
		"noncestr":  nonce,
		"timestamp": ts,
		"sign":      sign,
	}, nil
}

// signSHA256WithRSA 对待签名报文执行 SHA256withRSA（PKCS#1 v1.5）签名并返回 Base64 字符串。
func signSHA256WithRSA(priv *rsa.PrivateKey, message string) (string, error) {
	digest := sha256.Sum256([]byte(message))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

// verifySHA256WithRSA 使用指定 RSA 公钥校验微信 APIv3 响应或回调签名。
func verifySHA256WithRSA(pub *rsa.PublicKey, message, signatureB64 string) error {
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(signatureB64))
	if err != nil {
		return fmt.Errorf("decode signature base64: %w", err)
	}
	digest := sha256.Sum256([]byte(message))
	if err = rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig); err != nil {
		return fmt.Errorf("verify rsa signature failed: %w", err)
	}
	return nil
}

// parseRSAPrivateKey 兼容解析 PKCS#8 与 PKCS#1 PEM（及裸 Base64）格式的商户私钥。
func parseRSAPrivateKey(raw string) (*rsa.PrivateKey, error) {
	trimmed := strings.TrimSpace(raw)
	block, _ := pem.Decode([]byte(trimmed))
	var der []byte
	if block != nil {
		der = block.Bytes
	} else {
		cleaned := strings.NewReplacer("\r", "", "\n", "", " ", "").Replace(trimmed)
		var err error
		der, err = base64.StdEncoding.DecodeString(cleaned)
		if err != nil {
			return nil, errors.New("invalid rsa private key format")
		}
	}
	if key, err := x509.ParsePKCS8PrivateKey(der); err == nil {
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("pkcs8 key is not rsa")
		}
		return rsaKey, nil
	}
	return x509.ParsePKCS1PrivateKey(der)
}

// parseRSAPublicKey 兼容解析 PKIX / PKCS#1 PEM 及 X.509 证书格式的 RSA 公钥。
func parseRSAPublicKey(raw string) (*rsa.PublicKey, error) {
	trimmed := strings.TrimSpace(raw)
	if strings.Contains(trimmed, "BEGIN CERTIFICATE") {
		_, pub, err := parseCertPublicKey(trimmed)
		return pub, err
	}
	block, _ := pem.Decode([]byte(trimmed))
	var der []byte
	if block != nil {
		der = block.Bytes
	} else {
		cleaned := strings.NewReplacer("\r", "", "\n", "", " ", "").Replace(trimmed)
		var err error
		der, err = base64.StdEncoding.DecodeString(cleaned)
		if err != nil {
			return nil, errors.New("invalid rsa public key format")
		}
	}
	if pubAny, err := x509.ParsePKIXPublicKey(der); err == nil {
		pub, ok := pubAny.(*rsa.PublicKey)
		if !ok {
			return nil, errors.New("pkix key is not rsa")
		}
		return pub, nil
	}
	return x509.ParsePKCS1PublicKey(der)
}

// parseCertPublicKey 解析 X.509 平台证书并提取十六进制大写序列号与 RSA 公钥。
func parseCertPublicKey(certPEM string) (string, *rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(certPEM)))
	if block == nil {
		return "", nil, errors.New("invalid x509 certificate pem")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return "", nil, err
	}
	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return "", nil, errors.New("certificate public key is not rsa")
	}
	serial := strings.ToUpper(cert.SerialNumber.Text(16))
	return serial, pub, nil
}

// randomNonce 生成指定字节数对应的随机大写十六进制字符串。
func randomNonce(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	return strings.ToUpper(hex.EncodeToString(buf)), nil
}

// credentialFingerprint 为当前微信账号凭据计算缓存指纹，凭据轮换时自动触发重建。
func credentialFingerprint(creds *paygateway.AccountCredentials) string {
	wx := creds.Wechat
	if wx == nil {
		wx = &paygateway.WechatCredentials{}
	}
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%d|%s|%s|%d|%s|%s|%d",
		creds.AccountID, creds.MchID, wx.SerialNo, creds.SignMode,
		wx.PublicKeyID, wx.PublicKey, creds.UpdatedAt.UnixNano(),
	)
	return hex.EncodeToString(h.Sum(nil))
}
