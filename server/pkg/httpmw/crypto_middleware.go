package httpmw

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	"project.com/pkg/cryptox"
	"project.com/pkg/httpx"
)

const (
	// HeaderEncrypt 标明客户端请求采用了应用层加密协议（固定值 v1）。
	HeaderEncrypt = "X-Encrypt"
	// HeaderEncryptKey 供无请求体的 GET 请求传递经 RSA-OAEP 加密后的 Base64 AES 密钥。
	HeaderEncryptKey = "X-Encrypt-Key"
	// HeaderEncrypted 标明服务端响应的 data 字段已采用对应版本的 AES-GCM 加密。
	HeaderEncrypted = "X-Encrypted"

	maxEncryptedBodyBytes = 10 << 20
)

// CryptoTransportMiddleware 负责在全局配置开启时透明解密客户端请求体并加密响应信封中的 data 字段。
type CryptoTransportMiddleware struct {
	mode   string
	cipher *cryptox.Cipher
}

// NewCryptoTransportMiddleware 按全局模式与 RSA 加解密器创建传输层加密中间件。
func NewCryptoTransportMiddleware(mode string, cipher *cryptox.Cipher) *CryptoTransportMiddleware {
	normalized := strings.ToLower(strings.TrimSpace(mode))
	if normalized == "" {
		normalized = conf.CryptoModeOff
	}
	return &CryptoTransportMiddleware{mode: normalized, cipher: cipher}
}

// Mode 返回当前生效的全局加密模式（off / optional / required）。
func (m *CryptoTransportMiddleware) Mode() string {
	if m == nil {
		return conf.CryptoModeOff
	}
	return m.mode
}

// Cipher 返回当前加载的 RSA 加解密器实例（未配置或 off 时可能为 nil）。
func (m *CryptoTransportMiddleware) Cipher() *cryptox.Cipher {
	if m == nil {
		return nil
	}
	return m.cipher
}

// Handler 返回标准 Gin 中间件：自动跳过聚合子请求与已验签免加密的 sysKey 调用，按模式执行请求解密与响应 data 加密。
func (m *CryptoTransportMiddleware) Handler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if m == nil || m.mode == conf.CryptoModeOff || m.cipher == nil {
			ctx.Next()
			return
		}
		if httpx.IsBatchSubRequest(ctx.Request.Context()) {
			ctx.Next()
			return
		}
		encVer := strings.TrimSpace(ctx.GetHeader(HeaderEncrypt))
		if encVer == "" {
			if shouldBypassRequiredEncryption(ctx) || m.mode != conf.CryptoModeRequired {
				ctx.Next()
				return
			}
			httpx.Failure(ctx, http.StatusBadRequest, "ENCRYPTION_REQUIRED", "当前服务已开启强制加密传输")
			ctx.Abort()
			return
		}
		if encVer != cryptox.VersionV1 {
			httpx.Failure(ctx, http.StatusBadRequest, "DECRYPT_FAILED", "不支持的加密协议版本")
			ctx.Abort()
			return
		}
		aesKey, err := m.decryptIncomingRequest(ctx)
		if err != nil {
			httpx.Failure(ctx, http.StatusBadRequest, "DECRYPT_FAILED", "请求解密失败或密文格式无效")
			ctx.Abort()
			return
		}
		origWriter := ctx.Writer
		bufWriter := &cryptoResponseBuffer{ResponseWriter: origWriter, status: http.StatusOK}
		ctx.Writer = bufWriter
		ctx.Next()
		ctx.Writer = origWriter
		writeEncryptedOrRawResponse(origWriter, bufWriter, aesKey)
	}
}

// shouldBypassRequiredEncryption 判断当前请求是否允许豁免强制传输加密（已验签免加密 sysKey 或公共收银台免登接口）。
func shouldBypassRequiredEncryption(ctx *gin.Context) bool {
	if principal, ok := GetUserPrincipal(ctx); ok && principal.Internal && principal.SkipCrypto {
		return true
	}
	switch ctx.FullPath() {
	case "/api/v1/orders/checkout", "/api/v1/orders/pay/initiate", "/api/v1/orders/pay/sync":
		return true
	default:
		return false
	}
}

// decryptIncomingRequest 根据请求方法与请求头/请求体解包临时 AES 密钥，并将解密后的明文写回 Request.Body。
func (m *CryptoTransportMiddleware) decryptIncomingRequest(ctx *gin.Context) ([]byte, error) {
	keyHeader := strings.TrimSpace(ctx.GetHeader(HeaderEncryptKey))
	if isBodylessMethod(ctx.Request.Method) {
		return m.cipher.UnwrapKey(keyHeader)
	}
	rawBody, err := readLimitedBody(ctx.Request.Body, maxEncryptedBodyBytes)
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(rawBody)
	if len(trimmed) == 0 && keyHeader != "" {
		ctx.Request.Body = io.NopCloser(bytes.NewReader(nil))
		ctx.Request.ContentLength = 0
		return m.cipher.UnwrapKey(keyHeader)
	}
	env, err := cryptox.ParseRequestEnvelope(trimmed)
	if err != nil {
		return nil, err
	}
	plain, aesKey, err := m.cipher.DecryptRequest(env)
	if err != nil {
		return nil, err
	}
	ctx.Request.Body = io.NopCloser(bytes.NewReader(plain))
	ctx.Request.ContentLength = int64(len(plain))
	return aesKey, nil
}

// isBodylessMethod 判断 HTTP 方法是否属于无请求体的只读请求。
func isBodylessMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

// readLimitedBody 在大小上限内读取请求体原始字节并安全关闭原 Reader。
func readLimitedBody(body io.ReadCloser, limit int64) ([]byte, error) {
	if body == nil {
		return nil, nil
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, cryptox.ErrDecryptFailed
	}
	return data, nil
}

type cryptoResponseBuffer struct {
	gin.ResponseWriter
	body   bytes.Buffer
	status int
}

// WriteHeader 仅记录业务状态码，延迟到响应加密完成后再真正写出。
func (w *cryptoResponseBuffer) WriteHeader(code int) {
	w.status = code
}

// WriteHeaderNow 抑制 Gin 提前刷出响应头，确保外层可补写 X-Encrypted 头与新的字节流。
func (w *cryptoResponseBuffer) WriteHeaderNow() {}

// Write 将响应字节写入内存缓冲区待统一加密处理。
func (w *cryptoResponseBuffer) Write(p []byte) (int, error) {
	return w.body.Write(p)
}

// WriteString 将字符串响应写入内存缓冲区待统一加密处理。
func (w *cryptoResponseBuffer) WriteString(s string) (int, error) {
	return w.body.WriteString(s)
}

// Status 返回缓冲期间记录的 HTTP 状态码。
func (w *cryptoResponseBuffer) Status() int {
	return w.status
}

// Size 返回当前缓冲响应体的字节数。
func (w *cryptoResponseBuffer) Size() int {
	return w.body.Len()
}

// writeEncryptedOrRawResponse 若缓冲内容符合统一响应信封格式则仅加密 data 字段并写回，否则原样透传。
func writeEncryptedOrRawResponse(orig gin.ResponseWriter, buf *cryptoResponseBuffer, aesKey []byte) {
	raw := buf.body.Bytes()
	if len(raw) == 0 || !strings.Contains(strings.ToLower(orig.Header().Get("Content-Type")), "application/json") {
		orig.WriteHeader(buf.status)
		_, _ = orig.Write(raw)
		return
	}
	var env map[string]json.RawMessage
	if err := json.Unmarshal(raw, &env); err != nil {
		orig.WriteHeader(buf.status)
		_, _ = orig.Write(raw)
		return
	}
	dataRaw, hasData := env["data"]
	if !hasData || len(bytes.TrimSpace(dataRaw)) == 0 || bytes.Equal(bytes.TrimSpace(dataRaw), []byte("null")) {
		orig.WriteHeader(buf.status)
		_, _ = orig.Write(raw)
		return
	}
	encData, err := cryptox.EncryptResponseData(aesKey, dataRaw)
	if err != nil {
		orig.WriteHeader(buf.status)
		_, _ = orig.Write(raw)
		return
	}
	encBytes, err := json.Marshal(encData)
	if err != nil {
		orig.WriteHeader(buf.status)
		_, _ = orig.Write(raw)
		return
	}
	env["data"] = encBytes
	out, err := json.Marshal(env)
	if err != nil {
		orig.WriteHeader(buf.status)
		_, _ = orig.Write(raw)
		return
	}
	orig.Header().Del("Content-Length")
	orig.Header().Set(HeaderEncrypted, cryptox.VersionV1)
	orig.WriteHeader(buf.status)
	_, _ = orig.Write(out)
}
