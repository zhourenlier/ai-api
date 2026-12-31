package v1

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
)

type productCreateRequest struct {
	ProductKey  string `json:"productKey"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type productUpdateRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Status      int    `json:"status"`
}

type productResponse struct {
	ID                int        `json:"id"`
	ProductKey        string     `json:"productKey"`
	Name              string     `json:"name"`
	Description       string     `json:"description"`
	DBName            string     `json:"dbName"`
	DBSource          string     `json:"dbSource"`
	QueueMode         string     `json:"queueMode"`
	Status            int        `json:"status"`
	SchemaVersion     string     `json:"schemaVersion"`
	ProvisionAttempts int        `json:"provisionAttempts"`
	LastError         string     `json:"lastError"`
	LastRequestedAt   *time.Time `json:"lastRequestedAt"`
	LastMigratedAt    *time.Time `json:"lastMigratedAt"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}

type productOptionResponse struct {
	ID         int    `json:"id"`
	ProductKey string `json:"productKey"`
	Name       string `json:"name"`
}

// ProductServer 处理管理端主库产品 CRUD 与建库重试接口。
type ProductServer struct{ products ProductService }

// NewProductServer 创建管理端产品管理 HTTP Handler。
func NewProductServer(products ProductService) *ProductServer {
	return &ProductServer{products: products}
}

// List 按可选整数状态分页返回产品列表。
func (s *ProductServer) List(ctx *gin.Context) {
	statusFilter, err := parseOptionalNonNegativeInt(ctx.Query("status"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_STATUS", "产品状态筛选值必须为非负整数")
		return
	}
	currentPage := page(ctx)
	items, total, err := s.products.List(ctx.Request.Context(), statusFilter, currentPage, principal(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]productResponse, 0, len(items))
	for _, item := range items {
		views = append(views, productView(item))
	}
	httpx.Success(ctx, pageResponse[productResponse]{Items: views, Total: total, Page: currentPage.Page, PageSize: currentPage.PageSize}, "products loaded")
}

// Options 返回当前管理员有权访问的 ready 状态产品下拉选项，供管理端顶栏切换器使用。
func (s *ProductServer) Options(ctx *gin.Context) {
	items, err := s.products.ListOptions(ctx.Request.Context(), principal(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]productOptionResponse, 0, len(items))
	for _, item := range items {
		views = append(views, productOptionResponse{ID: item.ID, ProductKey: item.ProductKey, Name: item.Name})
	}
	httpx.Success(ctx, struct {
		Items []productOptionResponse `json:"items"`
	}{Items: views}, "product options loaded")
}

// Get 返回单个产品详情及建库状态，供前端轮询建库进度。
func (s *ProductServer) Get(ctx *gin.Context) {
	item, err := s.products.Get(ctx.Request.Context(), id(ctx), principal(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, productView(item), "product loaded")
}

// Create 校验参数创建产品并投递异步建库任务，成功返回 HTTP 201。
func (s *ProductServer) Create(ctx *gin.Context) {
	var body productCreateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	item, err := s.products.Create(ctx.Request.Context(), model.ProductCreateInput{
		ProductKey:  body.ProductKey,
		Name:        body.Name,
		Description: body.Description,
	}, principal(ctx), meta(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, strconv.Itoa(item.ID))
	httpx.Created(ctx, productView(item), "product created")
}

// Update 更新产品名称、描述与启停状态。
func (s *ProductServer) Update(ctx *gin.Context) {
	var body productUpdateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	targetID := id(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	item, err := s.products.Update(ctx.Request.Context(), targetID, model.ProductUpdateInput{
		Name:        body.Name,
		Description: body.Description,
		Status:      body.Status,
	}, principal(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, productView(item), "product updated")
}

// Provision 手动重新投递异步建库任务，成功受理返回 HTTP 202。
func (s *ProductServer) Provision(ctx *gin.Context) {
	targetID := id(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	item, err := s.products.Provision(ctx.Request.Context(), targetID, principal(ctx), meta(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Accepted(ctx, productView(item), "product provision requested")
}

// productView 将产品领域模型转换为显式 HTTP 响应结构。
func productView(item model.Product) productResponse {
	return productResponse{
		ID:                item.ID,
		ProductKey:        item.ProductKey,
		Name:              item.Name,
		Description:       item.Description,
		DBName:            item.DBName,
		DBSource:          item.DBSource,
		QueueMode:         item.QueueMode,
		Status:            item.Status,
		SchemaVersion:     item.SchemaVersion,
		ProvisionAttempts: item.ProvisionAttempts,
		LastError:         item.LastError,
		LastRequestedAt:   item.LastRequestedAt,
		LastMigratedAt:    item.LastMigratedAt,
		CreatedAt:         item.CreatedAt,
		UpdatedAt:         item.UpdatedAt,
	}
}
