package v1

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/api/model"
	"project.com/services/common"
)

type userRegisterRequest struct {
	Username string  `json:"username"`
	Password string  `json:"password"`
	Nickname string  `json:"nickname"`
	Phone    *string `json:"phone"`
}

type userLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type userLoginResponse struct {
	Token string             `json:"token"`
	User  publicUserResponse `json:"user"`
}

type publicUserResponse struct {
	ID        int       `json:"id"`
	Username  string    `json:"username"`
	Nickname  string    `json:"nickname"`
	Status    int       `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

// UserServer 处理用户端注册与公开信息查询 HTTP 接口。
type UserServer struct{ users UserService }

// NewUserServer 创建用户端用户 HTTP Handler。
func NewUserServer(users UserService) *UserServer {
	return &UserServer{users: users}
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
	created, err := s.users.Register(ctx.Request.Context(), model.ProductTarget{
		ID:        prod.ID,
		Key:       prod.Key,
		QueueMode: prod.QueueMode,
	}, model.UserRegisterInput{
		Username: body.Username,
		Password: body.Password,
		Nickname: body.Nickname,
		Phone:    body.Phone,
	}, requestIDValue)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Created(ctx, publicUserView(created), "user registered")
}

// Login 校验客户端用户名密码并返回绑定当前设备码的用户访问令牌。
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
	result, err := s.users.Login(ctx.Request.Context(), model.ProductTarget{
		ID:        prod.ID,
		Key:       prod.Key,
		QueueMode: prod.QueueMode,
	}, model.UserLoginInput{
		Username:   body.Username,
		Password:   body.Password,
		DeviceCode: common.GetDeviceCode(ctx),
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, userLoginResponse{
		Token: result.Token,
		User:  publicUserView(result.User),
	}, "user logged in")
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
	found, err := s.users.Get(ctx.Request.Context(), model.ProductTarget{
		ID:        prod.ID,
		Key:       prod.Key,
		QueueMode: prod.QueueMode,
	}, principal.UserID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, publicUserView(found), "user loaded")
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
	found, err := s.users.Get(ctx.Request.Context(), model.ProductTarget{
		ID:        prod.ID,
		Key:       prod.Key,
		QueueMode: prod.QueueMode,
	}, userID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, publicUserView(found), "user loaded")
}

// publicUserView 将用户领域模型转换为不含敏感字段的公开 HTTP 响应。
func publicUserView(item model.User) publicUserResponse {
	return publicUserResponse{
		ID:        item.ID,
		Username:  item.Username,
		Nickname:  item.Nickname,
		Status:    item.Status,
		CreatedAt: item.CreatedAt,
	}
}
