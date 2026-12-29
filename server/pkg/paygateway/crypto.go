package paygateway

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	sharedmodel "project.com/model"
)

var (
	// ErrInvalidPayToken 表示免登录订单支付令牌格式非法、签名不匹配或已过期。
	ErrInvalidPayToken = errors.New("invalid or expired order pay token")
)

// SecretCipher 使用 AES-256-GCM 加密与解密主库 payment_accounts 中的商户私钥、证书与 APIv3 密钥。
type SecretCipher struct {
	key []byte
}

// NewSecretCipher 基于主密钥派生的 32 字节 SHA-256 密钥构造支付凭证加解密器。
func NewSecretCipher(masterKey string) *SecretCipher {
	sum := sha256.Sum256([]byte(strings.TrimSpace(masterKey)))
	return &SecretCipher{key: sum[:]}
}

// Encrypt 将明文密钥或证书内容加密为带随机 Nonce 的 Base64 密文；空输入返回空字符串。
func (c *SecretCipher) Encrypt(plain string) (string, error) {
	trimmed := strings.TrimSpace(plain)
	if trimmed == "" {
		return "", nil
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(trimmed), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt 将 Base64 密文解密还原为明文私钥或证书；空输入返回空字符串。
func (c *SecretCipher) Decrypt(encoded string) (string, error) {
	trimmed := strings.TrimSpace(encoded)
	if trimmed == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	nonce := raw[:gcm.NonceSize()]
	plain, err := gcm.Open(nil, nonce, raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// PayTokenCodec 负责签发与校验公共收银台免登录订单令牌（HMAC-SHA256 绑定 product_id + order_no + expire_at）。
type PayTokenCodec struct {
	secret []byte
}

// NewPayTokenCodec 基于服务端主密钥派生独立子密钥构造免登录订单令牌编解码器。
func NewPayTokenCodec(masterKey string) *PayTokenCodec {
	sum := sha256.Sum256([]byte("pay-token:" + strings.TrimSpace(masterKey)))
	return &PayTokenCodec{secret: sum[:]}
}

// Sign 为指定产品下的单笔订单签发绑定过期时间的免登录支付令牌（格式 <expUnix>.<base64urlSig>）。
func (c *PayTokenCodec) Sign(productID int, orderNo string, expireAt time.Time) string {
	exp := expireAt.UTC().Unix()
	mac := c.computeMAC(productID, strings.TrimSpace(orderNo), exp)
	return fmt.Sprintf("%d.%s", exp, base64.RawURLEncoding.EncodeToString(mac))
}

// Verify 校验免登录支付令牌签名、所属产品与订单号是否完全匹配且未超过有效期。
func (c *PayTokenCodec) Verify(token string, productID int, orderNo string, now time.Time) error {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 2 {
		return ErrInvalidPayToken
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || exp <= 0 {
		return ErrInvalidPayToken
	}
	if now.UTC().Unix() > exp {
		return ErrInvalidPayToken
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ErrInvalidPayToken
	}
	expected := c.computeMAC(productID, strings.TrimSpace(orderNo), exp)
	if !hmac.Equal(sig, expected) {
		return ErrInvalidPayToken
	}
	return nil
}

// CheckoutOAuthState 描述公共收银台发起微信静默授权时随 state 往返的防篡改回跳上下文。
type CheckoutOAuthState struct {
	ProductKey string
	OrderNo    string
	PayToken   string
}

// SignCheckoutOAuthState 生成带 10 分钟有效期的 HMAC-SHA256 签名 OAuth state（严禁外部伪造任意回跳目标）。
func (c *PayTokenCodec) SignCheckoutOAuthState(productKey, orderNo, payToken string, now time.Time) string {
	exp := now.UTC().Add(10 * time.Minute).Unix()
	payload := fmt.Sprintf("%s|%s|%s|%d", strings.TrimSpace(productKey), strings.TrimSpace(orderNo), strings.TrimSpace(payToken), exp)
	mac := hmac.New(sha256.New, c.secret)
	_, _ = mac.Write([]byte("oauth-state:" + payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + sig
}

// VerifyCheckoutOAuthState 校验微信 OAuth 回跳 state 的签名与有效期，还原收银台回跳上下文。
func (c *PayTokenCodec) VerifyCheckoutOAuthState(state string, now time.Time) (CheckoutOAuthState, error) {
	parts := strings.Split(strings.TrimSpace(state), ".")
	if len(parts) != 2 {
		return CheckoutOAuthState{}, ErrInvalidPayToken
	}
	rawPayload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return CheckoutOAuthState{}, ErrInvalidPayToken
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return CheckoutOAuthState{}, ErrInvalidPayToken
	}
	mac := hmac.New(sha256.New, c.secret)
	_, _ = mac.Write([]byte("oauth-state:" + string(rawPayload)))
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return CheckoutOAuthState{}, ErrInvalidPayToken
	}
	fields := strings.Split(string(rawPayload), "|")
	if len(fields) != 4 {
		return CheckoutOAuthState{}, ErrInvalidPayToken
	}
	exp, err := strconv.ParseInt(fields[3], 10, 64)
	if err != nil || now.UTC().Unix() > exp {
		return CheckoutOAuthState{}, ErrInvalidPayToken
	}
	return CheckoutOAuthState{
		ProductKey: fields[0],
		OrderNo:    fields[1],
		PayToken:   fields[2],
	}, nil
}

// computeMAC 计算 (productID, orderNo, expUnix) 的 HMAC-SHA256 摘要。
func (c *PayTokenCodec) computeMAC(productID int, orderNo string, exp int64) []byte {
	mac := hmac.New(sha256.New, c.secret)
	_, _ = fmt.Fprintf(mac, "%d|%s|%d", productID, orderNo, exp)
	return mac.Sum(nil)
}

// DecryptAccountInput 封装将主库密文支付账号解密为运行时凭证所需的全部字段。
type DecryptAccountInput struct {
	AccountID int
	Code      string
	Provider  int
	MchID     string
	AppID     string
	SignMode  int
	IsSandbox bool
	Config    sharedmodel.PaymentAccountConfig
	UpdatedAt time.Time
}

// DecryptAccountCredentials 将主库密文 PaymentAccountConfig 按渠道解密组装为运行时网关凭证对象。
func (c *SecretCipher) DecryptAccountCredentials(in DecryptAccountInput) (*AccountCredentials, error) {
	privKey, err := c.Decrypt(in.Config.PrivateKeyEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt private key: %w", err)
	}
	creds := &AccountCredentials{
		AccountID:         in.AccountID,
		Code:              in.Code,
		Provider:          in.Provider,
		MchID:             in.MchID,
		AppID:             in.AppID,
		SignMode:          in.SignMode,
		IsSandbox:         in.IsSandbox,
		PrivateKey:        privKey,
		NotifyURLOverride: in.Config.NotifyURLOverride,
		UpdatedAt:         in.UpdatedAt,
	}
	switch in.Provider {
	case sharedmodel.PayChannelAlipay:
		ali, aliErr := c.decryptAlipayCreds(in.Config)
		if aliErr != nil {
			return nil, aliErr
		}
		creds.Alipay = ali
	case sharedmodel.PayChannelWechat:
		wx, wxErr := c.decryptWechatCreds(in.Config)
		if wxErr != nil {
			return nil, wxErr
		}
		creds.Wechat = wx
	}
	return creds, nil
}

// decryptAlipayCreds 解密支付宝渠道专属公钥与证书链凭证。
func (c *SecretCipher) decryptAlipayCreds(cfg sharedmodel.PaymentAccountConfig) (*AlipayCredentials, error) {
	pubKey, err := c.Decrypt(cfg.AlipayPublicKeyEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt alipay public key: %w", err)
	}
	appCert, err := c.Decrypt(cfg.AppCertEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt alipay app cert: %w", err)
	}
	pubCert, err := c.Decrypt(cfg.AlipayPublicCertEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt alipay public cert: %w", err)
	}
	rootCert, err := c.Decrypt(cfg.AlipayRootCertEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt alipay root cert: %w", err)
	}
	return &AlipayCredentials{
		PublicKey:  pubKey,
		AppCert:    appCert,
		PublicCert: pubCert,
		RootCert:   rootCert,
	}, nil
}

// decryptWechatCreds 解密微信支付 APIv3 专属密钥、公钥/平台证书与可选 OAuth Secret。
func (c *SecretCipher) decryptWechatCreds(cfg sharedmodel.PaymentAccountConfig) (*WechatCredentials, error) {
	v3Key, err := c.Decrypt(cfg.WechatAPIV3KeyEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt wechat api v3 key: %w", err)
	}
	pubKey, err := c.Decrypt(cfg.WechatPublicKeyEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt wechat public key: %w", err)
	}
	platCert, err := c.Decrypt(cfg.WechatPlatformCert)
	if err != nil {
		return nil, fmt.Errorf("decrypt wechat platform cert: %w", err)
	}
	mpSecret, err := c.Decrypt(cfg.WechatMPSecretEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt wechat mp secret: %w", err)
	}
	miniSecret, err := c.Decrypt(cfg.WechatMiniAppSecretEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt wechat miniapp secret: %w", err)
	}
	return &WechatCredentials{
		APIV3Key:      v3Key,
		SerialNo:      strings.TrimSpace(cfg.WechatSerialNo),
		PublicKeyID:   strings.TrimSpace(cfg.WechatPublicKeyID),
		PublicKey:     pubKey,
		PlatformCert:  platCert,
		MPSecret:      mpSecret,
		MiniAppSecret: miniSecret,
		AppIDs:        cfg.WechatAppIDs,
	}, nil
}
