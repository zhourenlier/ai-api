package v1

import (
	"github.com/gin-gonic/gin"
	"project.com/conf"
	"project.com/pkg/cryptox"
	"project.com/pkg/httpx"
)

type cryptoPublicKeyResponse struct {
	Mode      string `json:"mode"`
	Alg       string `json:"alg"`
	PublicKey string `json:"publicKey"`
}

// CryptoServer 处理用户端公开查询传输层加密模式与 RSA 公钥的 HTTP 接口。
type CryptoServer struct {
	mode   string
	cipher *cryptox.Cipher
}

// NewCryptoServer 创建用户端公钥配置 HTTP Handler。
func NewCryptoServer(config *conf.Configs, cipher *cryptox.Cipher) *CryptoServer {
	mode := conf.CryptoModeOff
	if config != nil {
		mode = config.Crypto.NormalizedMode()
	}
	return &CryptoServer{mode: mode, cipher: cipher}
}

// GetPublicKey 返回当前全局加密模式、算法标识与 SPKI PEM 格式公钥（本接口自身永不加密）。
func (s *CryptoServer) GetPublicKey(ctx *gin.Context) {
	pubKey := ""
	if s.mode != conf.CryptoModeOff && s.cipher != nil {
		pubKey = s.cipher.PublicKeyPEM()
	}
	httpx.Success(ctx, cryptoPublicKeyResponse{
		Mode:      s.mode,
		Alg:       cryptox.AlgorithmLabel,
		PublicKey: pubKey,
	}, "crypto public key loaded")
}
