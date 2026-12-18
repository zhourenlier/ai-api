package v1

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
	"project.com/services/common"
)

type productUserUpdateRequest struct {
	Nickname string `json:"nickname"`
	Status   int    `json:"status"`
}

type productUserResponse struct {
	ID        int       `json:"id"`
	Username  string    `json:"username"`
	Nickname  string    `json:"nickname"`
	Phone     *string   `json:"phone"`
	Status    int       `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ProductUserServer 处理管理端按当前所选产品 ID 查询和更新产品子库用户的 HTTP 接口。
type ProductUserServer struct{ users ProductUserService }

// NewProductUserServer 创建管理端产品用户 HTTP Handler。
func NewProductUserServer(users ProductUserService) *ProductUserServer {
	return &ProductUserServer{users: users}
}

// List 查询当前切换产品子库中的用户分页列表。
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
	currentPage := page(ctx)
	items, total, err := s.users.List(ctx.Request.Context(), prod.ID, ctx.Query("username"), statusFilter, currentPage)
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

// Update 更新当前切换产品子库中指定用户的昵称与状态。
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
		Nickname: body.Nickname,
		Status:   body.Status,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, productUserView(item), "product user updated")
}

// productUserView 将产品用户领域模型转换为显式 HTTP 响应结构。
func productUserView(item model.ProductUser) productUserResponse {
	return productUserResponse{
		ID:        item.ID,
		Username:  item.Username,
		Nickname:  item.Nickname,
		Phone:     item.Phone,
		Status:    item.Status,
		CreatedAt: item.CreatedAt,
		UpdatedAt: item.UpdatedAt,
	}
}
