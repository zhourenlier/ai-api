package v1

import (
	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
)

type AuthServer struct{ auth AuthService }

// NewAuthServer 创建认证模块的 HTTP Handler。
func NewAuthServer(auth AuthService) *AuthServer { return &AuthServer{auth: auth} }

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginResponse struct {
	AccessToken string            `json:"accessToken"`
	Admin       principalResponse `json:"admin"`
}

// Login 校验凭据并签发管理员访问令牌。
func (s *AuthServer) Login(ctx *gin.Context) {
	var request loginRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		httpx.Failure(ctx, 400, "INVALID_REQUEST", "请求参数无效")
		return
	}
	token, account, err := s.auth.Login(ctx.Request.Context(), request.Username, request.Password, meta(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, loginResponse{AccessToken: token, Admin: principalView(account)}, "登录成功")
}

// Logout 撤销已认证主体的会话并记录登录日志。
func (s *AuthServer) Logout(ctx *gin.Context) {
	if err := s.auth.Logout(ctx.Request.Context(), principal(ctx), meta(ctx)); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, "已退出登录")
}

// Me 返回已认证管理员主体，不重新执行权限授权。
func (s *AuthServer) Me(ctx *gin.Context) { httpx.Success(ctx, principalView(principal(ctx)), "ok") }
