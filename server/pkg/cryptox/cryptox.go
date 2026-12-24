// Package cryptox 实现基于 RSA-OAEP-2048(SHA-256) 与 AES-256-GCM 的客户端请求/响应混合加解密与信封编解码。
package cryptox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	// VersionV1 定义当前混合加密协议版本号。
	VersionV1 = "v1"
	// AlgorithmLabel 描述对外暴露的混合加密组合算法标识。
	AlgorithmLabel = "RSA-OAEP-256+A256GCM"
	// AESKeySize 为 AES-256 密钥字节长度（32 字节）。
	AESKeySize = 32
	// GCMNonceSize 为 AES-GCM 标准 IV 字节长度（12 字节）。
	GCMNonceSize = 12
	// MinRSABits 为允许的最小 RSA 密钥位数。
	MinRSABits = 2048
)

var (
	// ErrInvalidKey 表示私钥文件缺失、格式错误或密钥位数低于安全下限。
	ErrInvalidKey = errors.New("invalid rsa private key")
	// ErrDecryptFailed 表示信封格式异常、密钥解包失败或 AES-GCM 完整性校验失败。
	ErrDecryptFailed = errors.New("decrypt failed")
)

// RequestEnvelope 描述客户端加密提交的请求体 JSON 信封结构。
type RequestEnvelope struct {
	Key  string `json:"key"`
	IV   string `json:"iv"`
	Data string `json:"data"`
}

// ResponseData 描述服务端返回信封中被加密替换的 data 字段结构。
type ResponseData struct {
	Enc string `json:"enc"`
	IV  string `json:"iv"`
	CT  string `json:"ct"`
}

// Cipher 持有单一 RSA 私钥与派生 SPKI PEM 公钥，提供并发安全的请求解包、响应加密与调试加解密能力。
type Cipher struct {
	privateKey   *rsa.PrivateKey
	publicKeyPEM string
}

// NewFromPrivateKeyFile 从磁盘 PEM 文件加载 PKCS#8 或 PKCS#1 RSA 私钥并构建加解密器。
func NewFromPrivateKeyFile(path string) (*Cipher, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, ErrInvalidKey
	}
	raw, err := os.ReadFile(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidKey, err)
	}
	return NewFromPrivateKeyPEM(raw)
}

// NewFromPrivateKeyPEM 从 PEM 字节切片解析 RSA 私钥并构建加解密器。
func NewFromPrivateKeyPEM(pemBytes []byte) (*Cipher, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, ErrInvalidKey
	}
	var priv *rsa.PrivateKey
	if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return nil, ErrInvalidKey
		}
		priv = rsaKey
	} else if rsaKey, err1 := x509.ParsePKCS1PrivateKey(block.Bytes); err1 == nil {
		priv = rsaKey
	} else {
		return nil, ErrInvalidKey
	}
	return NewFromPrivateKey(priv)
}

// NewFromPrivateKey 使用内存中的 RSA 私钥构建加解密器（适用于测试或动态注入场景）。
func NewFromPrivateKey(priv *rsa.PrivateKey) (*Cipher, error) {
	if priv == nil || priv.N.BitLen() < MinRSABits {
		return nil, ErrInvalidKey
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return nil, err
	}
	pubPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: pubDER,
	})
	return &Cipher{
		privateKey:   priv,
		publicKeyPEM: string(pubPEM),
	}, nil
}

// GeneratePrivateKey 生成指定位数的 RSA 私钥并编码为 PKCS#8 PEM 字节（默认 2048 位）。
func GeneratePrivateKey(bits int) (*rsa.PrivateKey, []byte, error) {
	if bits < MinRSABits {
		bits = MinRSABits
	}
	priv, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		return nil, nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, nil, err
	}
	block := pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: der,
	})
	return priv, block, nil
}

// PublicKeyPEM 返回 SPKI 格式的 RSA 公钥 PEM 文本，供客户端 WebCrypto 直接导入。
func (c *Cipher) PublicKeyPEM() string {
	if c == nil {
		return ""
	}
	return c.publicKeyPEM
}

// WrapKey 使用当前公钥以 RSA-OAEP(SHA-256) 加密 32 字节 AES 密钥并返回 Base64 字符串。
func (c *Cipher) WrapKey(aesKey []byte) (string, error) {
	if c == nil || len(aesKey) != AESKeySize {
		return "", ErrDecryptFailed
	}
	enc, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, &c.privateKey.PublicKey, aesKey, nil)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(enc), nil
}

// UnwrapKey 使用当前私钥解包 Base64 编码的 RSA-OAEP(SHA-256) 密文，还原 32 字节 AES 密钥。
func (c *Cipher) UnwrapKey(encryptedKeyB64 string) ([]byte, error) {
	if c == nil {
		return nil, ErrDecryptFailed
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encryptedKeyB64))
	if err != nil || len(raw) == 0 {
		return nil, ErrDecryptFailed
	}
	aesKey, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, c.privateKey, raw, nil)
	if err != nil || len(aesKey) != AESKeySize {
		return nil, ErrDecryptFailed
	}
	return aesKey, nil
}

// EncryptRequest 生成随机 AES-256 密钥与 IV，将明文字节封装为标准请求密文信封并返回临时 AES 密钥。
func (c *Cipher) EncryptRequest(plaintext []byte) (RequestEnvelope, []byte, error) {
	if c == nil {
		return RequestEnvelope{}, nil, ErrInvalidKey
	}
	aesKey, err := randomBytes(AESKeySize)
	if err != nil {
		return RequestEnvelope{}, nil, err
	}
	iv, err := randomBytes(GCMNonceSize)
	if err != nil {
		return RequestEnvelope{}, nil, err
	}
	wrappedKey, err := c.WrapKey(aesKey)
	if err != nil {
		return RequestEnvelope{}, nil, err
	}
	ct, err := aesGCMEncrypt(aesKey, iv, plaintext)
	if err != nil {
		return RequestEnvelope{}, nil, err
	}
	return RequestEnvelope{
		Key:  wrappedKey,
		IV:   base64.StdEncoding.EncodeToString(iv),
		Data: base64.StdEncoding.EncodeToString(ct),
	}, aesKey, nil
}

// DecryptRequest 解析请求密文信封，返回还原后的明文字节与本次请求使用的 32 字节 AES 密钥。
func (c *Cipher) DecryptRequest(env RequestEnvelope) ([]byte, []byte, error) {
	aesKey, err := c.UnwrapKey(env.Key)
	if err != nil {
		return nil, nil, ErrDecryptFailed
	}
	iv, err := base64.StdEncoding.DecodeString(strings.TrimSpace(env.IV))
	if err != nil || len(iv) != GCMNonceSize {
		return nil, nil, ErrDecryptFailed
	}
	ct, err := base64.StdEncoding.DecodeString(strings.TrimSpace(env.Data))
	if err != nil || len(ct) == 0 {
		return nil, nil, ErrDecryptFailed
	}
	plain, err := aesGCMDecrypt(aesKey, iv, ct)
	if err != nil {
		return nil, nil, ErrDecryptFailed
	}
	return plain, aesKey, nil
}

// EncryptResponseData 使用本次请求的 AES-256 密钥与新随机 IV 加密响应 data 的 JSON 字节。
func EncryptResponseData(aesKey, plainJSON []byte) (ResponseData, error) {
	if len(aesKey) != AESKeySize {
		return ResponseData{}, ErrDecryptFailed
	}
	iv, err := randomBytes(GCMNonceSize)
	if err != nil {
		return ResponseData{}, err
	}
	ct, err := aesGCMEncrypt(aesKey, iv, plainJSON)
	if err != nil {
		return ResponseData{}, err
	}
	return ResponseData{
		Enc: VersionV1,
		IV:  base64.StdEncoding.EncodeToString(iv),
		CT:  base64.StdEncoding.EncodeToString(ct),
	}, nil
}

// DecryptResponseData 使用指定 32 字节 AES 密钥解密响应 data 密文结构，还原原始 JSON 字节。
func DecryptResponseData(aesKey []byte, data ResponseData) ([]byte, error) {
	if len(aesKey) != AESKeySize || strings.TrimSpace(data.Enc) != VersionV1 {
		return nil, ErrDecryptFailed
	}
	iv, err := base64.StdEncoding.DecodeString(strings.TrimSpace(data.IV))
	if err != nil || len(iv) != GCMNonceSize {
		return nil, ErrDecryptFailed
	}
	ct, err := base64.StdEncoding.DecodeString(strings.TrimSpace(data.CT))
	if err != nil || len(ct) == 0 {
		return nil, ErrDecryptFailed
	}
	return aesGCMDecrypt(aesKey, iv, ct)
}

// ParseRequestEnvelope 从 JSON 字节反序列化客户端请求密文信封并校验必填字段。
func ParseRequestEnvelope(body []byte) (RequestEnvelope, error) {
	var env RequestEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return RequestEnvelope{}, ErrDecryptFailed
	}
	if strings.TrimSpace(env.Key) == "" || strings.TrimSpace(env.IV) == "" || strings.TrimSpace(env.Data) == "" {
		return RequestEnvelope{}, ErrDecryptFailed
	}
	return env, nil
}

// aesGCMEncrypt 执行标准 AES-256-GCM 加密（输出密文末尾附带 16 字节认证标签）。
func aesGCMEncrypt(key, iv, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Seal(nil, iv, plaintext, nil), nil
}

// aesGCMDecrypt 执行标准 AES-256-GCM 解密并校验完整性认证标签。
func aesGCMDecrypt(key, iv, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrDecryptFailed
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, ErrDecryptFailed
	}
	plain, err := gcm.Open(nil, iv, ciphertext, nil)
	if err != nil {
		return nil, ErrDecryptFailed
	}
	return plain, nil
}

// randomBytes 从加密安全随机源读取指定长度的随机字节切片。
func randomBytes(n int) ([]byte, error) {
	buf := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return nil, err
	}
	return buf, nil
}
