package v1

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/pkg/storage"
	"project.com/services/api/model"
	"project.com/services/common"
)

type authConfigResponse struct {
	PasswordRegisterEnabled bool     `json:"passwordRegisterEnabled"`
	PasswordLoginEnabled    bool     `json:"passwordLoginEnabled"`
	WebOAuthProviders       []string `json:"webOAuthProviders"`
	MPOAuthProviders        []string `json:"mpOAuthProviders"`
	MiniAppOAuthProviders   []string `json:"miniAppOAuthProviders"`
	CDNBaseURL              string   `json:"cdnBaseUrl"`
}

// AuthConfigServer 处理客户端公开认证开关与静态资源 CDN 根域名查询接口。
type AuthConfigServer struct {
	configs AuthConfigService
	store   storage.Storage
}

// NewAuthConfigServer 创建客户端认证配置 HTTP Handler。
func NewAuthConfigServer(configs AuthConfigService, store storage.Storage) *AuthConfigServer {
	return &AuthConfigServer{configs: configs, store: store}
}

// GetConfig 返回当前产品的账号密码注册与登录开关状态，供前端控制入口展示。
func (s *AuthConfigServer) GetConfig(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	cfg, err := s.configs.GetConfig(ctx.Request.Context(), model.ProductTarget{
		ID:        prod.ID,
		Key:       prod.Key,
		QueueMode: prod.QueueMode,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	cdnBaseURL := ""
	if s.store != nil {
		cdnBaseURL = s.store.CDNBaseURL()
	}
	httpx.Success(ctx, authConfigResponse{
		PasswordRegisterEnabled: cfg.PasswordRegisterEnabled,
		PasswordLoginEnabled:    cfg.PasswordLoginEnabled,
		WebOAuthProviders:       nonNilStrings(cfg.WebOAuthProviders),
		MPOAuthProviders:        nonNilStrings(cfg.MPOAuthProviders),
		MiniAppOAuthProviders:   nonNilStrings(cfg.MiniAppOAuthProviders),
		CDNBaseURL:              cdnBaseURL,
	}, "auth config loaded")
}

// nonNilStrings 确保 JSON 序列化数组字段恒输出 [] 而非 null。
func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
