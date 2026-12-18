package v1

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
	"project.com/services/common"
)

type sourceCreateRequest struct {
	Name string `json:"name"`
}

type sourceResponse struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

type sourceDailyStatResponse struct {
	StatDate          string    `json:"statDate"`
	SourceID          int       `json:"sourceId"`
	SourceName        string    `json:"sourceName"`
	EventType         int       `json:"eventType"`
	TotalCount        int64     `json:"totalCount"`
	UniqueDeviceCount int64     `json:"uniqueDeviceCount"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type sourceEventLogResponse struct {
	ID         int       `json:"id"`
	SourceID   int       `json:"sourceId"`
	SourceName string    `json:"sourceName"`
	EventType  int       `json:"eventType"`
	Os         int       `json:"os"`
	DeviceCode string    `json:"deviceCode"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type sourceEventLogCursorResponse struct {
	Items      []sourceEventLogResponse `json:"items"`
	NextCursor int                      `json:"nextCursor"`
	HasMore    bool                     `json:"hasMore"`
}

// SourceServer 处理管理端当前所选产品的推广渠道维护、每日闭环汇总与设备事件明细日志接口。
type SourceServer struct {
	sources SourceService
}

// NewSourceServer 创建管理端推广渠道与事件统计 HTTP Handler。
func NewSourceServer(sources SourceService) *SourceServer {
	return &SourceServer{sources: sources}
}

// ListSources 分页查询当前产品的推广渠道列表。
func (s *SourceServer) ListSources(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	currentPage := page(ctx)
	items, total, err := s.sources.ListSources(ctx.Request.Context(), prod.ID, ctx.Query("keyword"), currentPage)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]sourceResponse, 0, len(items))
	for _, item := range items {
		views = append(views, sourceResponse{ID: item.ID, Name: item.Name, CreatedAt: item.CreatedAt})
	}
	httpx.Success(ctx, pageResponse[sourceResponse]{Items: views, Total: total, Page: currentPage.Page, PageSize: currentPage.PageSize}, "sources loaded")
}

// CreateSource 在当前产品子库中新增推广渠道，成功返回 HTTP 201。
func (s *SourceServer) CreateSource(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body sourceCreateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	created, err := s.sources.CreateSource(ctx.Request.Context(), prod.ID, body.Name)
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, strconv.Itoa(created.ID))
	httpx.Created(ctx, sourceResponse{ID: created.ID, Name: created.Name, CreatedAt: created.CreatedAt}, "source created")
}

// DeleteSource 删除当前产品子库中未被引用且非 default 的误建推广渠道。
func (s *SourceServer) DeleteSource(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	targetID := id(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	if err := s.sources.DeleteSource(ctx.Request.Context(), prod.ID, targetID); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, "source deleted")
}

// ListDailyStats 按日期区间、渠道与整数事件类型查询每日推广闭环 PV/UV 汇总。
func (s *SourceServer) ListDailyStats(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	sourceID, err := parseOptionalPositiveInt(ctx.Query("sourceId"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "sourceId 必须为正整数")
		return
	}
	eventType, err := parseOptionalPositiveInt(ctx.Query("eventType"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "eventType 必须为正整数")
		return
	}
	items, err := s.sources.ListDailyStats(ctx.Request.Context(), prod.ID, model.SourceDailyStatFilter{
		StartDate: strings.TrimSpace(ctx.Query("startDate")),
		EndDate:   strings.TrimSpace(ctx.Query("endDate")),
		SourceID:  sourceID,
		EventType: eventType,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]sourceDailyStatResponse, 0, len(items))
	for _, item := range items {
		views = append(views, sourceDailyStatResponse{
			StatDate:          item.StatDate,
			SourceID:          item.SourceID,
			SourceName:        item.SourceName,
			EventType:         item.EventType,
			TotalCount:        item.TotalCount,
			UniqueDeviceCount: item.UniqueDeviceCount,
			UpdatedAt:         item.UpdatedAt,
		})
	}
	httpx.Success(ctx, struct {
		Items []sourceDailyStatResponse `json:"items"`
	}{Items: views}, "source daily stats loaded")
}

// ListEventLogs 按设备码、渠道、事件类型、操作系统平台与时间区间游标分页查询单条设备事件明细日志。
func (s *SourceServer) ListEventLogs(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	filter, errCode, errMsg := parseEventLogFilter(ctx)
	if errCode != "" {
		httpx.Failure(ctx, http.StatusBadRequest, errCode, errMsg)
		return
	}
	result, err := s.sources.ListEventLogs(ctx.Request.Context(), prod.ID, filter)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]sourceEventLogResponse, 0, len(result.Items))
	for _, item := range result.Items {
		views = append(views, sourceEventLogResponse{
			ID:         item.ID,
			SourceID:   item.SourceID,
			SourceName: item.SourceName,
			EventType:  item.EventType,
			Os:         item.Os,
			DeviceCode: item.DeviceCode,
			CreatedAt:  item.CreatedAt,
			UpdatedAt:  item.UpdatedAt,
		})
	}
	httpx.Success(ctx, sourceEventLogCursorResponse{
		Items:      views,
		NextCursor: result.NextCursor,
		HasMore:    result.HasMore,
	}, "source event logs loaded")
}

// parseEventLogFilter 解析并校验事件明细游标分页查询参数，保持 Handler 函数精炼。
func parseEventLogFilter(ctx *gin.Context) (model.SourceEventLogFilter, string, string) {
	sourceID, err := parseOptionalPositiveInt(ctx.Query("sourceId"))
	if err != nil {
		return model.SourceEventLogFilter{}, "INVALID_REQUEST", "sourceId 必须为正整数"
	}
	eventType, err := parseOptionalPositiveInt(ctx.Query("eventType"))
	if err != nil {
		return model.SourceEventLogFilter{}, "INVALID_REQUEST", "eventType 必须为正整数"
	}
	osFilter, err := parseOptionalNonNegativeInt(ctx.Query("os"))
	if err != nil {
		return model.SourceEventLogFilter{}, "INVALID_DEVICE_OS", "os 必须为非负整数"
	}
	cursor, err := parseOptionalPositiveInt(ctx.Query("cursor"))
	if err != nil {
		return model.SourceEventLogFilter{}, "INVALID_REQUEST", "cursor 必须为正整数"
	}
	limit, err := parseOptionalPositiveInt(ctx.Query("limit"))
	if err != nil {
		return model.SourceEventLogFilter{}, "INVALID_REQUEST", "limit 必须为正整数"
	}
	startAt, err := parseOptionalRFC3339(ctx.Query("startAt"))
	if err != nil {
		return model.SourceEventLogFilter{}, "INVALID_DATE", "startAt 必须为 RFC3339 时间格式"
	}
	endAt, err := parseOptionalRFC3339(ctx.Query("endAt"))
	if err != nil {
		return model.SourceEventLogFilter{}, "INVALID_DATE", "endAt 必须为 RFC3339 时间格式"
	}
	return model.SourceEventLogFilter{
		DeviceCode: ctx.Query("deviceCode"),
		SourceID:   sourceID,
		EventType:  eventType,
		Os:         osFilter,
		StartAt:    startAt,
		EndAt:      endAt,
		Cursor:     cursor,
		Limit:      limit,
	}, "", ""
}

// parseOptionalNonNegativeInt 解析可选非负整数查询参数，空字符串返回 nil。
func parseOptionalNonNegativeInt(raw string) (*int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	val, err := strconv.Atoi(trimmed)
	if err != nil || val < 0 {
		return nil, strconv.ErrSyntax
	}
	return &val, nil
}

// parseOptionalPositiveInt 解析可选正整数查询参数，空字符串返回 0。
func parseOptionalPositiveInt(raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	val, err := strconv.Atoi(trimmed)
	if err != nil || val <= 0 {
		return 0, strconv.ErrSyntax
	}
	return val, nil
}

// parseOptionalRFC3339 解析可选 RFC3339 时间查询参数，空字符串返回 nil。
func parseOptionalRFC3339(raw string) (*time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}
