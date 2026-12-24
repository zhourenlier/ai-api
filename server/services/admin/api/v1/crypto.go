package v1

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	"project.com/pkg/cryptox"
	"project.com/pkg/httpx"
)

type adminCryptoEncryptRequest struct {
	Plaintext string `json:"plaintext"`
}

type adminCryptoEncryptResponse struct {
	Mode         string                  `json:"mode"`
	Alg          string                  `json:"alg"`
	Headers      map[string]string       `json:"headers"`
	Envelope     cryptox.RequestEnvelope `json:"envelope"`
	AESKeyBase64 string                  `json:"aesKeyBase64"`
}

type adminCryptoDecryptRequest struct {
	Target        string                   `json:"target"`
	Envelope      *cryptox.RequestEnvelope `json:"envelope"`
	EncryptedData *cryptox.ResponseData    `json:"encryptedData"`
	Key           string                   `json:"key"`
	AESKeyBase64  string                   `json:"aesKeyBase64"`
}

type adminCryptoDecryptResponse struct {
	Target       string `json:"target"`
	Plaintext    string `json:"plaintext"`
	AESKeyBase64 string `json:"aesKeyBase64"`
}

// CryptoServer 处理管理端受权限与审计保护的传输层加解密调试接口。
type CryptoServer struct {
	mode   string
	cipher *cryptox.Cipher
}

// NewCryptoServer 创建管理端加解密调试 HTTP Handler。
func NewCryptoServer(config *conf.Configs, cipher *cryptox.Cipher) *CryptoServer {
	mode := conf.CryptoModeOff
	if config != nil {
		mode = config.Crypto.NormalizedMode()
	}
	return &CryptoServer{mode: mode, cipher: cipher}
}

// Encrypt 将输入的明文 JSON 文本加密为标准客户端请求密文信封，供管理端联调验证使用。
func (s *CryptoServer) Encrypt(ctx *gin.Context) {
	if s.cipher == nil {
		httpx.Failure(ctx, http.StatusServiceUnavailable, "CRYPTO_KEY_UNCONFIGURED", "服务端未配置 RSA 私钥文件，无法执行加解密调试")
		return
	}
	var body adminCryptoEncryptRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	trimmed := strings.TrimSpace(body.Plaintext)
	if trimmed == "" || !json.Valid([]byte(trimmed)) {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "plaintext 必须为合法的非空 JSON 文本")
		return
	}
	env, aesKey, err := s.cipher.EncryptRequest([]byte(trimmed))
	if err != nil {
		httpx.Failure(ctx, http.StatusInternalServerError, "CRYPTO_ENCRYPT_FAILED", "密文生成失败")
		return
	}
	httpx.Success(ctx, adminCryptoEncryptResponse{
		Mode:         s.mode,
		Alg:          cryptox.AlgorithmLabel,
		Headers:      map[string]string{"X-Encrypt": cryptox.VersionV1},
		Envelope:     env,
		AESKeyBase64: base64.StdEncoding.EncodeToString(aesKey),
	}, "plaintext encrypted")
}

// Decrypt 解密抓包获取的客户端请求信封或服务端响应 data 密文，供受授权管理员排查联调使用。
func (s *CryptoServer) Decrypt(ctx *gin.Context) {
	if s.cipher == nil {
		httpx.Failure(ctx, http.StatusServiceUnavailable, "CRYPTO_KEY_UNCONFIGURED", "服务端未配置 RSA 私钥文件，无法执行加解密调试")
		return
	}
	var body adminCryptoDecryptRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	target := strings.ToLower(strings.TrimSpace(body.Target))
	if target == "" {
		if body.EncryptedData != nil {
			target = "response"
		} else {
			target = "request"
		}
	}
	switch target {
	case "request":
		s.decryptRequestTarget(ctx, body.Envelope)
	case "response":
		s.decryptResponseTarget(ctx, body)
	default:
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "target 仅支持 request 或 response")
	}
}

// decryptRequestTarget 解密客户端请求密文信封并输出原始明文与临时 AES 密钥。
func (s *CryptoServer) decryptRequestTarget(ctx *gin.Context, env *cryptox.RequestEnvelope) {
	if env == nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "解密请求模式必须提供 envelope")
		return
	}
	plain, aesKey, err := s.cipher.DecryptRequest(*env)
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "DECRYPT_FAILED", "请求密文解密失败，请检查密钥与信封格式")
		return
	}
	httpx.Success(ctx, adminCryptoDecryptResponse{
		Target:       "request",
		Plaintext:    string(plain),
		AESKeyBase64: base64.StdEncoding.EncodeToString(aesKey),
	}, "request decrypted")
}

// decryptResponseTarget 凭请求 RSA key 或临时 aesKeyBase64 解密服务端响应 data 密文。
func (s *CryptoServer) decryptResponseTarget(ctx *gin.Context, body adminCryptoDecryptRequest) {
	if body.EncryptedData == nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "解密响应模式必须提供 encryptedData")
		return
	}
	aesKey, err := s.resolveAESKey(body.Key, body.AESKeyBase64)
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "DECRYPT_FAILED", "无法解析响应解密密钥，请提供有效的请求 key 或 aesKeyBase64")
		return
	}
	plain, err := cryptox.DecryptResponseData(aesKey, *body.EncryptedData)
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "DECRYPT_FAILED", "响应密文解密失败，请核对密钥与密文内容")
		return
	}
	httpx.Success(ctx, adminCryptoDecryptResponse{
		Target:       "response",
		Plaintext:    string(plain),
		AESKeyBase64: base64.StdEncoding.EncodeToString(aesKey),
	}, "response decrypted")
}

// resolveAESKey 优先通过服务端私钥解包请求的 RSA key，否则直接解码传入的 Base64 AES-256 密钥。
func (s *CryptoServer) resolveAESKey(wrappedKey, aesKeyB64 string) ([]byte, error) {
	if strings.TrimSpace(wrappedKey) != "" {
		return s.cipher.UnwrapKey(wrappedKey)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(aesKeyB64))
	if err != nil || len(decoded) != cryptox.AESKeySize {
		return nil, cryptox.ErrDecryptFailed
	}
	return decoded, nil
}
