package v1

import (
	"time"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
)

type AuthServer struct{ auth AuthService }

// NewAuthServer 创建认证与个人安全中心 HTTP Handler。
func NewAuthServer(auth AuthService) *AuthServer { return &AuthServer{auth: auth} }

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	TotpCode string `json:"totpCode"`
}

type loginTotpRequest struct {
	ChallengeToken string `json:"challengeToken"`
	TotpCode       string `json:"totpCode"`
}

type loginResponse struct {
	AccessToken    string             `json:"accessToken,omitempty"`
	Admin          *principalResponse `json:"admin,omitempty"`
	RequiresTotp   bool               `json:"requiresTotp,omitempty"`
	ChallengeToken string             `json:"challengeToken,omitempty"`
}

type adminSecurityResponse struct {
	TotpEnabled        bool       `json:"totpEnabled"`
	PasswordChangedAt  *time.Time `json:"passwordChangedAt,omitempty"`
	PasswordAgeDays    int        `json:"passwordAgeDays"`
	PasswordMaxAgeDays int        `json:"passwordMaxAgeDays"`
	PasswordExpired    bool       `json:"passwordExpired"`
	IPWhitelistEnabled bool       `json:"ipWhitelistEnabled"`
}

type totpSetupResponse struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauthUri"`
	Issuer     string `json:"issuer"`
}

// Login 校验凭据与可选 2FA 动态码，返回正式访问令牌或两步登录 Challenge。
func (s *AuthServer) Login(ctx *gin.Context) {
	var request loginRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		httpx.Failure(ctx, 400, "INVALID_REQUEST", "请求参数无效")
		return
	}
	res, err := s.auth.Login(ctx.Request.Context(), request.Username, request.Password, request.TotpCode, meta(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	if res.RequiresTOTP {
		httpx.Success(ctx, loginResponse{RequiresTotp: true, ChallengeToken: res.ChallengeToken}, "请输入两步验证码")
		return
	}
	view := principalView(res.Admin)
	httpx.Success(ctx, loginResponse{AccessToken: res.AccessToken, Admin: &view}, "登录成功")
}

// LoginTotp 校验两步登录一次性 Challenge 与 6 位动态码并签发管理员访问令牌。
func (s *AuthServer) LoginTotp(ctx *gin.Context) {
	var request loginTotpRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		httpx.Failure(ctx, 400, "INVALID_REQUEST", "请求参数无效")
		return
	}
	res, err := s.auth.LoginTotp(ctx.Request.Context(), request.ChallengeToken, request.TotpCode, meta(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	view := principalView(res.Admin)
	httpx.Success(ctx, loginResponse{AccessToken: res.AccessToken, Admin: &view}, "登录成功")
}

// Logout 撤销已认证主体的会话并记录登录日志。
func (s *AuthServer) Logout(ctx *gin.Context) {
	if err := s.auth.Logout(ctx.Request.Context(), principal(ctx), meta(ctx)); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, "已退出登录")
}

// Me 返回已认证管理员主体与安全状态，不重新执行权限授权。
func (s *AuthServer) Me(ctx *gin.Context) { httpx.Success(ctx, principalView(principal(ctx)), "ok") }

// GetMySecurity 返回当前已认证管理员的 2FA 状态、密码修改提醒与 IP 白名单开关。
func (s *AuthServer) GetMySecurity(ctx *gin.Context) {
	status, err := s.auth.GetMySecurity(ctx.Request.Context(), principal(ctx).AdminID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, adminSecurityResponse{
		TotpEnabled:        status.TOTPEnabled,
		PasswordChangedAt:  status.PasswordChangedAt,
		PasswordAgeDays:    status.PasswordAgeDays,
		PasswordMaxAgeDays: status.PasswordMaxAgeDays,
		PasswordExpired:    status.PasswordExpired,
		IPWhitelistEnabled: status.IPWhitelistEnabled,
	}, "ok")
}

// ChangeMyPassword 允许当前登录管理员在验证旧密码后自助修改密码并吊销其他旧会话。
func (s *AuthServer) ChangeMyPassword(ctx *gin.Context) {
	var request struct {
		OldPassword string `json:"oldPassword"`
		NewPassword string `json:"newPassword"`
	}
	if err := ctx.ShouldBindJSON(&request); err != nil {
		httpx.Failure(ctx, 400, "INVALID_REQUEST", "请求参数无效")
		return
	}
	if err := s.auth.ChangeMyPassword(ctx.Request.Context(), principal(ctx).AdminID, request.OldPassword, request.NewPassword); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, "密码修改成功，请重新登录")
}

// SetupMyTOTP 生成用于谷歌验证器扫码绑定的临时 Base32 密钥与 otpauth URI。
func (s *AuthServer) SetupMyTOTP(ctx *gin.Context) {
	setup, err := s.auth.SetupMyTOTP(ctx.Request.Context(), principal(ctx).AdminID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, totpSetupResponse{
		Secret:     setup.Secret,
		OTPAuthURI: setup.OTPAuthURI,
		Issuer:     setup.Issuer,
	}, "ok")
}

// EnableMyTOTP 核验 6 位动态验证码后正式启用当前管理员的 TOTP 两步验证。
func (s *AuthServer) EnableMyTOTP(ctx *gin.Context) {
	var request struct {
		TotpCode string `json:"totpCode"`
	}
	if err := ctx.ShouldBindJSON(&request); err != nil {
		httpx.Failure(ctx, 400, "INVALID_REQUEST", "请求参数无效")
		return
	}
	if err := s.auth.EnableMyTOTP(ctx.Request.Context(), principal(ctx).AdminID, request.TotpCode); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, "两步验证已开启")
}

// DisableMyTOTP 校验当前密码与 6 位动态验证码后关闭当前管理员的 TOTP 两步验证。
func (s *AuthServer) DisableMyTOTP(ctx *gin.Context) {
	var request struct {
		Password string `json:"password"`
		TotpCode string `json:"totpCode"`
	}
	if err := ctx.ShouldBindJSON(&request); err != nil {
		httpx.Failure(ctx, 400, "INVALID_REQUEST", "请求参数无效")
		return
	}
	if err := s.auth.DisableMyTOTP(ctx.Request.Context(), principal(ctx).AdminID, request.Password, request.TotpCode); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, "两步验证已关闭")
}
