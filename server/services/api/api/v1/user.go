package v1

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	sharedmodel "project.com/model"
	"project.com/pkg/httpx"
	"project.com/services/api/model"
	"project.com/services/common"
)

type userRegisterRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Nickname string `json:"nickname"`
}

type userLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type userPhoneLoginRequest struct {
	Phone string `json:"phone"`
	Code  string `json:"code"`
}

type userEmailLoginRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

type userEmailBindRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

type userRefreshTokenRequest struct {
	RefreshToken string `json:"refreshToken"`
}

type userUpdateProfileRequest struct {
	Nickname *string `json:"nickname"`
	Avatar   *string `json:"avatar"`
}

type userChangePasswordRequest struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

type userCancelRequest struct {
	Password string `json:"password"`
	Reason   string `json:"reason"`
}

type userTokenPairResponse struct {
	AccessToken      string    `json:"accessToken"`
	AccessExpiresAt  time.Time `json:"accessExpiresAt"`
	RefreshToken     string    `json:"refreshToken"`
	RefreshExpiresAt time.Time `json:"refreshExpiresAt"`
}

type userLoginResponse struct {
	Token            string             `json:"token"`
	AccessToken      string             `json:"accessToken"`
	AccessExpiresAt  time.Time          `json:"accessExpiresAt"`
	RefreshToken     string             `json:"refreshToken"`
	RefreshExpiresAt time.Time          `json:"refreshExpiresAt"`
	User             publicUserResponse `json:"user"`
}

type publicUserResponse struct {
	ID         int                            `json:"id"`
	Username   string                         `json:"username"`
	Nickname   string                         `json:"nickname"`
	Avatar     string                         `json:"avatar"`
	Phone      *string                        `json:"phone,omitempty"`
	Email      *string                        `json:"email,omitempty"`
	Status     int                            `json:"status"`
	Membership *model.ClientMembershipSummary `json:"membership,omitempty"`
	CreatedAt  time.Time                      `json:"createdAt"`
}

// UserServer 处理用户端注册、双 Token 登录/刷新/退出、资料维护、改密与注销 HTTP 接口。
type UserServer struct {
	users       UserService
	memberships MembershipService
}

// NewUserServer 创建用户端用户 HTTP Handler。
func NewUserServer(users UserService) *UserServer {
	return &UserServer{users: users}
}

// SetMembershipService 注入可选会员服务，用于在 /api/v1/users/me 响应中附带轻量会员摘要。
func (s *UserServer) SetMembershipService(memberships MembershipService) *UserServer {
	s.memberships = memberships
	return s
}

// Register 在当前产品子库中注册新用户，成功返回 HTTP 201。
func (s *UserServer) Register(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body userRegisterRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	requestID, _ := ctx.Get(httpx.RequestIDKey)
	requestIDValue, _ := requestID.(string)
	created, err := s.users.Register(ctx.Request.Context(), productTarget(prod), model.UserRegisterInput{
		Username: body.Username,
		Password: body.Password,
		Nickname: body.Nickname,
	}, requestIDValue)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Created(ctx, publicUserView(created), "user registered")
}

// Login 校验客户端用户名密码、按设备上限管理在线会话并返回双 Token 凭证。
func (s *UserServer) Login(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body userLoginRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	result, err := s.users.Login(ctx.Request.Context(), productTarget(prod), model.UserLoginInput{
		Username:   body.Username,
		Password:   body.Password,
		DeviceCode: common.GetDeviceCode(ctx),
		Os:         common.GetDeviceOs(ctx),
		IP:         ctx.ClientIP(),
		UserAgent:  ctx.Request.UserAgent(),
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, userLoginResponse{
		Token:            result.Tokens.AccessToken,
		AccessToken:      result.Tokens.AccessToken,
		AccessExpiresAt:  result.Tokens.AccessExpiresAt,
		RefreshToken:     result.Tokens.RefreshToken,
		RefreshExpiresAt: result.Tokens.RefreshExpiresAt,
		User:             publicUserView(result.User),
	}, "user logged in")
}

// LoginByPhone 校验手机号短信验证码，未注册手机号自动创建账号并返回双 Token 凭证。
func (s *UserServer) LoginByPhone(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body userPhoneLoginRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	requestID, _ := ctx.Get(httpx.RequestIDKey)
	requestIDValue, _ := requestID.(string)
	result, err := s.users.LoginByPhone(ctx.Request.Context(), productTarget(prod), model.UserPhoneLoginInput{
		Phone:      body.Phone,
		Code:       body.Code,
		DeviceCode: common.GetDeviceCode(ctx),
		Os:         common.GetDeviceOs(ctx),
		IP:         ctx.ClientIP(),
		UserAgent:  ctx.Request.UserAgent(),
	}, requestIDValue)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, userLoginResponse{
		Token:            result.Tokens.AccessToken,
		AccessToken:      result.Tokens.AccessToken,
		AccessExpiresAt:  result.Tokens.AccessExpiresAt,
		RefreshToken:     result.Tokens.RefreshToken,
		RefreshExpiresAt: result.Tokens.RefreshExpiresAt,
		User:             publicUserView(result.User),
	}, "user logged in")
}

// LoginByEmail 校验邮箱验证码，未注册邮箱自动创建账号并返回双 Token 凭证。
func (s *UserServer) LoginByEmail(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body userEmailLoginRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	requestID, _ := ctx.Get(httpx.RequestIDKey)
	requestIDValue, _ := requestID.(string)
	result, err := s.users.LoginByEmail(ctx.Request.Context(), productTarget(prod), model.UserEmailLoginInput{
		Email:      body.Email,
		Code:       body.Code,
		DeviceCode: common.GetDeviceCode(ctx),
		Os:         common.GetDeviceOs(ctx),
		IP:         ctx.ClientIP(),
		UserAgent:  ctx.Request.UserAgent(),
	}, requestIDValue)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, userLoginResponse{
		Token:            result.Tokens.AccessToken,
		AccessToken:      result.Tokens.AccessToken,
		AccessExpiresAt:  result.Tokens.AccessExpiresAt,
		RefreshToken:     result.Tokens.RefreshToken,
		RefreshExpiresAt: result.Tokens.RefreshExpiresAt,
		User:             publicUserView(result.User),
	}, "user logged in")
}

// BindEmail 允许当前已登录用户通过邮箱验证码首次绑定或覆盖换绑邮箱。
func (s *UserServer) BindEmail(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	principal, authed := common.GetUserPrincipal(ctx)
	if !authed || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录后再绑定邮箱")
		return
	}
	var body userEmailBindRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	opType := sharedmodel.UserOperatorTypeUser
	if principal.Internal {
		opType = sharedmodel.UserOperatorTypeInternal
	}
	updated, err := s.users.BindEmail(ctx.Request.Context(), productTarget(prod), principal.UserID, model.UserEmailBindInput{
		Email:        body.Email,
		Code:         body.Code,
		IP:           ctx.ClientIP(),
		OperatorType: opType,
		ClientID:     principal.ClientID,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, publicUserView(updated), "email bound")
}

// RefreshToken 使用当前设备绑定的刷新凭证换取新一代 Access Token 与 Refresh Token。
func (s *UserServer) RefreshToken(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body userRefreshTokenRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	pair, err := s.users.RefreshToken(ctx.Request.Context(), productTarget(prod), model.UserRefreshInput{
		RefreshToken: body.RefreshToken,
		DeviceCode:   common.GetDeviceCode(ctx),
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, userTokenPairResponse{
		AccessToken:      pair.AccessToken,
		AccessExpiresAt:  pair.AccessExpiresAt,
		RefreshToken:     pair.RefreshToken,
		RefreshExpiresAt: pair.RefreshExpiresAt,
	}, "token refreshed")
}

// Logout 退出当前设备登录并立即吊销当前会话。
func (s *UserServer) Logout(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	principal, authed := common.GetUserPrincipal(ctx)
	if !authed || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录后再访问该接口")
		return
	}
	if err := s.users.Logout(ctx.Request.Context(), productTarget(prod), principal.UserID, principal.SessionID); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"loggedOut": true}, "user logged out")
}

// Me 查询当前已登录用户本人的公开资料。
func (s *UserServer) Me(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	principal, authed := common.GetUserPrincipal(ctx)
	if !authed || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录后再访问该接口")
		return
	}
	found, err := s.users.Get(ctx.Request.Context(), productTarget(prod), principal.UserID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	view := publicUserView(found)
	if s.memberships != nil {
		if summary, mErr := s.memberships.GetMyMembership(ctx.Request.Context(), productTarget(prod), principal.UserID); mErr == nil {
			view.Membership = &summary
		}
	}
	httpx.Success(ctx, view, "user loaded")
}

// UpdateProfile 允许当前已登录用户自助修改昵称与头像。
func (s *UserServer) UpdateProfile(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	principal, authed := common.GetUserPrincipal(ctx)
	if !authed || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录后再访问该接口")
		return
	}
	var body userUpdateProfileRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	opType := sharedmodel.UserOperatorTypeUser
	if principal.Internal {
		opType = sharedmodel.UserOperatorTypeInternal
	}
	updated, err := s.users.UpdateProfile(ctx.Request.Context(), productTarget(prod), principal.UserID, model.UserProfileUpdateInput{
		Nickname:     body.Nickname,
		Avatar:       body.Avatar,
		IP:           ctx.ClientIP(),
		OperatorType: opType,
		ClientID:     principal.ClientID,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, publicUserView(updated), "profile updated")
}

// ChangePassword 校验原密码后修改密码，保留当前设备在线并下线其他全部设备。
func (s *UserServer) ChangePassword(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	principal, authed := common.GetUserPrincipal(ctx)
	if !authed || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录后再访问该接口")
		return
	}
	var body userChangePasswordRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	if err := s.users.ChangePassword(ctx.Request.Context(), productTarget(prod), principal.UserID, model.UserPasswordChangeInput{
		OldPassword: body.OldPassword,
		NewPassword: body.NewPassword,
		SessionID:   principal.SessionID,
		IP:          ctx.ClientIP(),
	}); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"changed": true}, "password changed")
}

// CancelSelf 校验当前密码后自助注销账号，清空唯一联系字段、写入备份日志并吊销全部会话。
func (s *UserServer) CancelSelf(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	principal, authed := common.GetUserPrincipal(ctx)
	if !authed || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录后再访问该接口")
		return
	}
	var body userCancelRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	if err := s.users.CancelSelf(ctx.Request.Context(), productTarget(prod), principal.UserID, model.UserCancelInput{
		Password: body.Password,
		Reason:   body.Reason,
		IP:       ctx.ClientIP(),
	}); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"cancelled": true}, "user cancelled")
}

// Get 查询当前产品子库中指定用户的公开信息，仅允许已登录用户本人访问。
func (s *UserServer) Get(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	principal, authed := common.GetUserPrincipal(ctx)
	if !authed || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录后再访问该接口")
		return
	}
	userID, _ := strconv.Atoi(ctx.Param("id"))
	if userID != principal.UserID {
		httpx.Failure(ctx, http.StatusForbidden, "FORBIDDEN", "无权访问其他用户资料")
		return
	}
	found, err := s.users.Get(ctx.Request.Context(), productTarget(prod), userID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, publicUserView(found), "user loaded")
}

// productTarget 将公共中间件解析出的 ProductContext 转换为用户端领域目标结构。
func productTarget(prod common.ProductContext) model.ProductTarget {
	return model.ProductTarget{
		ID:        prod.ID,
		Key:       prod.Key,
		QueueMode: prod.QueueMode,
	}
}

// publicUserView 将用户领域模型转换为不含敏感字段的公开 HTTP 响应。
func publicUserView(item model.User) publicUserResponse {
	return publicUserResponse{
		ID:        item.ID,
		Username:  item.Username,
		Nickname:  item.Nickname,
		Avatar:    item.Avatar,
		Phone:     item.Phone,
		Email:     item.Email,
		Status:    item.Status,
		CreatedAt: item.CreatedAt,
	}
}
