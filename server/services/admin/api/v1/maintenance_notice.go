package v1

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
)

type maintenanceNoticeCreateRequest struct {
	ProductID int        `json:"productId"`
	Title     string     `json:"title"`
	Content   string     `json:"content"`
	Status    int        `json:"status"`
	StartAt   *time.Time `json:"startAt"`
	EndAt     *time.Time `json:"endAt"`
}

type maintenanceNoticeUpdateRequest struct {
	Title   string     `json:"title"`
	Content string     `json:"content"`
	Status  int        `json:"status"`
	StartAt *time.Time `json:"startAt"`
	EndAt   *time.Time `json:"endAt"`
}

type maintenanceNoticeResponse struct {
	ID        int        `json:"id"`
	ProductID int        `json:"productId"`
	Title     string     `json:"title"`
	Content   string     `json:"content"`
	Status    int        `json:"status"`
	StartAt   *time.Time `json:"startAt"`
	EndAt     *time.Time `json:"endAt"`
	UpdatedBy *int       `json:"updatedBy"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// MaintenanceNoticeServer 处理管理端单产品维护通知的 CRUD 与启停开关接口。
type MaintenanceNoticeServer struct{ notices MaintenanceNoticeService }

// NewMaintenanceNoticeServer 创建管理端单产品维护通知 HTTP Handler。
func NewMaintenanceNoticeServer(notices MaintenanceNoticeService) *MaintenanceNoticeServer {
	return &MaintenanceNoticeServer{notices: notices}
}

// List 按可选 productId 与状态分页返回单产品维护通知列表。
func (s *MaintenanceNoticeServer) List(ctx *gin.Context) {
	currentPage := page(ctx)
	var productID *int
	if raw := ctx.Query("productId"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			httpx.Failure(ctx, http.StatusBadRequest, "INVALID_MAINTENANCE_NOTICE", "productId 必须为正整数")
			return
		}
		productID = &parsed
	}
	statusFilter, err := parseOptionalNonNegativeInt(ctx.Query("status"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_MAINTENANCE_NOTICE", "维护通知状态筛选值必须为非负整数")
		return
	}
	items, total, err := s.notices.List(ctx.Request.Context(), productID, statusFilter, currentPage, principal(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]maintenanceNoticeResponse, 0, len(items))
	for _, item := range items {
		views = append(views, maintenanceNoticeView(item))
	}
	httpx.Success(ctx, pageResponse[maintenanceNoticeResponse]{Items: views, Total: total, Page: currentPage.Page, PageSize: currentPage.PageSize}, "maintenance notices loaded")
}

// Create 创建单产品维护通知，成功返回 HTTP 201。
func (s *MaintenanceNoticeServer) Create(ctx *gin.Context) {
	var body maintenanceNoticeCreateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	item, err := s.notices.Create(ctx.Request.Context(), model.MaintenanceNoticeCreateInput{
		ProductID: body.ProductID,
		Title:     body.Title,
		Content:   body.Content,
		Status:    body.Status,
		StartAt:   body.StartAt,
		EndAt:     body.EndAt,
	}, principal(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, strconv.Itoa(item.ID))
	httpx.Created(ctx, maintenanceNoticeView(item), "maintenance notice created")
}

// Update 更新单产品维护通知文案、时段或开关状态。
func (s *MaintenanceNoticeServer) Update(ctx *gin.Context) {
	var body maintenanceNoticeUpdateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	targetID := id(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	item, err := s.notices.Update(ctx.Request.Context(), targetID, model.MaintenanceNoticeUpdateInput{
		Title:   body.Title,
		Content: body.Content,
		Status:  body.Status,
		StartAt: body.StartAt,
		EndAt:   body.EndAt,
	}, principal(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, maintenanceNoticeView(item), "maintenance notice updated")
}

// Delete 删除已关闭的维护通知。
func (s *MaintenanceNoticeServer) Delete(ctx *gin.Context) {
	targetID := id(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	if err := s.notices.Delete(ctx.Request.Context(), targetID, principal(ctx)); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, "maintenance notice deleted")
}

// maintenanceNoticeView 将维护通知领域模型转换为显式 HTTP 响应结构。
func maintenanceNoticeView(item model.MaintenanceNotice) maintenanceNoticeResponse {
	return maintenanceNoticeResponse{
		ID:        item.ID,
		ProductID: item.ProductID,
		Title:     item.Title,
		Content:   item.Content,
		Status:    item.Status,
		StartAt:   item.StartAt,
		EndAt:     item.EndAt,
		UpdatedBy: item.UpdatedBy,
		CreatedAt: item.CreatedAt,
		UpdatedAt: item.UpdatedAt,
	}
}
