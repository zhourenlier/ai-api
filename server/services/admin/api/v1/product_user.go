package v1

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
	"project.com/services/common"
)

type optionalString struct {
	Set   bool
	Value *string
}

// UnmarshalJSON 解析 JSON 三态字符串字段，区分未传、显式置空 null 与字符串值。
func (o *optionalString) UnmarshalJSON(data []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		o.Value = nil
		return nil
	}
	var val string
	if err := json.Unmarshal(data, &val); err != nil {
		return err
	}
	o.Value = &val
	return nil
}

type productUserCreateRequest struct {
	Username string  `json:"username"`
	Password string  `json:"password"`
	Nickname string  `json:"nickname"`
	Avatar   string  `json:"avatar"`
	Phone    *string `json:"phone"`
	Email    *string `json:"email"`
	Remark   *string `json:"remark"`
	Status   int     `json:"status"`
}

type productUserUpdateRequest struct {
	Nickname string         `json:"nickname"`
	Avatar   *string        `json:"avatar"`
	Phone    optionalString `json:"phone"`
	Email    optionalString `json:"email"`
	Remark   optionalString `json:"remark"`
	Status   int            `json:"status"`
}

type productUserResetPasswordRequest struct {
	Password string `json:"password"`
}

type productUserCancelRequest struct {
	Reason string `json:"reason"`
}

type productUserResponse struct {
	ID          int        `json:"id"`
	Username    string     `json:"username"`
	Nickname    string     `json:"nickname"`
	Avatar      string     `json:"avatar"`
	Phone       *string    `json:"phone"`
	Email       *string    `json:"email"`
	RegisterWay int        `json:"registerWay"`
	Remark      *string    `json:"remark"`
	LastLoginAt *time.Time `json:"lastLoginAt"`
	Status      int        `json:"status"`
	CancelledAt *time.Time `json:"cancelledAt"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// ProductUserServer 处理管理端按当前所选产品 ID 查询、创建、编辑、注销用户及查看日志与会话的 HTTP 接口。
type ProductUserServer struct{ users ProductUserService }

// NewProductUserServer 创建管理端产品用户 HTTP Handler。
func NewProductUserServer(users ProductUserService) *ProductUserServer {
	return &ProductUserServer{users: users}
}

// List 查询当前切换产品子库中的用户分页列表，支持按 ID、用户名、手机号、邮箱与状态筛选。
func (s *ProductUserServer) List(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	statusFilter, err := parseOptionalNonNegativeInt(ctx.Query("status"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_USER", "用户状态筛选值必须为非负整数")
		return
	}
	idFilter, err := parseOptionalNonNegativeInt(ctx.Query("id"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_USER", "用户编号筛选值必须为正整数")
		return
	}
	currentPage := page(ctx)
	items, total, err := s.users.List(ctx.Request.Context(), prod.ID, model.ProductUserListFilter{
		ID:       idFilter,
		Username: ctx.Query("username"),
		Phone:    ctx.Query("phone"),
		Email:    ctx.Query("email"),
		Status:   statusFilter,
	}, currentPage)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]productUserResponse, 0, len(items))
	for _, item := range items {
		views = append(views, productUserView(item))
	}
	httpx.Success(ctx, pageResponse[productUserResponse]{Items: views, Total: total, Page: currentPage.Page, PageSize: currentPage.PageSize}, "product users loaded")
}

// Get 查询当前切换产品子库中的单个用户详情。
func (s *ProductUserServer) Get(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	item, err := s.users.Get(ctx.Request.Context(), prod.ID, id(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, productUserView(item), "product user loaded")
}

// Create 在当前切换产品子库中直接创建新用户，成功返回 HTTP 201。
func (s *ProductUserServer) Create(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body productUserCreateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	created, err := s.users.Create(ctx.Request.Context(), prod.ID, model.ProductUserCreateInput{
		Username: body.Username,
		Password: body.Password,
		Nickname: body.Nickname,
		Avatar:   body.Avatar,
		Phone:    body.Phone,
		Email:    body.Email,
		Remark:   body.Remark,
		Status:   body.Status,
	}, productUserActor(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, strconv.Itoa(created.ID))
	httpx.Created(ctx, productUserView(created), "product user created")
}

// Update 更新当前切换产品子库中指定用户的资料与启停状态。
func (s *ProductUserServer) Update(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body productUserUpdateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	targetID := id(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	item, err := s.users.Update(ctx.Request.Context(), prod.ID, targetID, model.ProductUserUpdateInput{
		Nickname:  body.Nickname,
		Avatar:    body.Avatar,
		Phone:     body.Phone.Value,
		SetPhone:  body.Phone.Set,
		Email:     body.Email.Value,
		SetEmail:  body.Email.Set,
		Remark:    body.Remark.Value,
		SetRemark: body.Remark.Set,
		Status:    body.Status,
	}, productUserActor(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, productUserView(item), "product user updated")
}

// ResetPassword 在后台重置指定用户密码并强制下线其全部在线设备。
func (s *ProductUserServer) ResetPassword(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body productUserResetPasswordRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	targetID := id(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	if err := s.users.ResetPassword(ctx.Request.Context(), prod.ID, targetID, body.Password, productUserActor(ctx)); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"reset": true}, "product user password reset")
}

// Cancel 在后台注销指定用户，清空唯一联系字段、备份快照到操作日志并吊销全部会话。
func (s *ProductUserServer) Cancel(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body productUserCancelRequest
	_ = ctx.ShouldBindJSON(&body)
	targetID := id(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	item, err := s.users.Cancel(ctx.Request.Context(), prod.ID, targetID, body.Reason, productUserActor(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, productUserView(item), "product user cancelled")
}

// productUserActor 从请求上下文提取当前管理员 ID 与来源 IP。
func productUserActor(ctx *gin.Context) model.ProductUserActor {
	actor := principal(ctx)
	return model.ProductUserActor{
		AdminID: actor.AdminID,
		IP:      ctx.ClientIP(),
	}
}

// productUserView 将产品用户领域模型转换为显式 HTTP 响应结构。
func productUserView(item model.ProductUser) productUserResponse {
	return productUserResponse{
		ID:          item.ID,
		Username:    item.Username,
		Nickname:    item.Nickname,
		Avatar:      item.Avatar,
		Phone:       item.Phone,
		Email:       item.Email,
		RegisterWay: item.RegisterWay,
		Remark:      item.Remark,
		LastLoginAt: item.LastLoginAt,
		Status:      item.Status,
		CancelledAt: item.CancelledAt,
		CreatedAt:   item.CreatedAt,
		UpdatedAt:   item.UpdatedAt,
	}
}
