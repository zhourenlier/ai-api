package v1

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/common"
)

type productUserRevokeSessionsRequest struct {
	SessionID string `json:"sessionId"`
}

type productUserOperationLogResponse struct {
	ID           int            `json:"id"`
	UserID       int            `json:"userId"`
	Type         int            `json:"type"`
	OperatorType int            `json:"operatorType"`
	OperatorID   int            `json:"operatorId"`
	OperatorName string         `json:"operatorName"`
	Params       map[string]any `json:"params"`
	IP           *string        `json:"ip"`
	CreatedAt    time.Time      `json:"createdAt"`
}

type productUserOperationLogPageResponse struct {
	Items      []productUserOperationLogResponse `json:"items"`
	NextCursor int                               `json:"nextCursor"`
	HasMore    bool                              `json:"hasMore"`
}

type productUserSessionResponse struct {
	ID               string     `json:"id"`
	UserID           int        `json:"userId"`
	DeviceCode       string     `json:"deviceCode"`
	Os               int        `json:"os"`
	IP               *string    `json:"ip"`
	UserAgent        string     `json:"userAgent"`
	LoginWay         int        `json:"loginWay"`
	TokenGen         int        `json:"tokenGen"`
	Active           bool       `json:"active"`
	RefreshExpiresAt time.Time  `json:"refreshExpiresAt"`
	LastRefreshedAt  *time.Time `json:"lastRefreshedAt"`
	CreatedAt        time.Time  `json:"createdAt"`
	RevokedAt        *time.Time `json:"revokedAt"`
	RevokeReason     *int       `json:"revokeReason"`
}

// ListOperationLogs 按游标分页查询指定用户的操作与注销备份日志。
func (s *ProductUserServer) ListOperationLogs(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	cursorID, _ := strconv.Atoi(ctx.Query("cursor"))
	limit, _ := strconv.Atoi(ctx.Query("limit"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	result, err := s.users.ListOperationLogs(ctx.Request.Context(), prod.ID, id(ctx), cursorID, limit)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]productUserOperationLogResponse, 0, len(result.Items))
	for _, item := range result.Items {
		views = append(views, productUserOperationLogResponse{
			ID:           item.ID,
			UserID:       item.UserID,
			Type:         item.Type,
			OperatorType: item.OperatorType,
			OperatorID:   item.OperatorID,
			OperatorName: item.OperatorName,
			Params:       item.Params,
			IP:           item.IP,
			CreatedAt:    item.CreatedAt,
		})
	}
	httpx.Success(ctx, productUserOperationLogPageResponse{
		Items:      views,
		NextCursor: result.NextCursor,
		HasMore:    result.HasMore,
	}, "product user operation logs loaded")
}

// ListSessions 分页查询指定用户的在线设备或全部登录会话记录。
func (s *ProductUserServer) ListSessions(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	activeOnly := strings.EqualFold(strings.TrimSpace(ctx.Query("active")), "true")
	currentPage := page(ctx)
	items, total, err := s.users.ListSessions(ctx.Request.Context(), prod.ID, id(ctx), activeOnly, currentPage)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]productUserSessionResponse, 0, len(items))
	for _, item := range items {
		views = append(views, productUserSessionResponse{
			ID:               item.ID,
			UserID:           item.UserID,
			DeviceCode:       item.DeviceCode,
			Os:               item.Os,
			IP:               item.IP,
			UserAgent:        item.UserAgent,
			LoginWay:         item.LoginWay,
			TokenGen:         item.TokenGen,
			Active:           item.Active,
			RefreshExpiresAt: item.RefreshExpiresAt,
			LastRefreshedAt:  item.LastRefreshedAt,
			CreatedAt:        item.CreatedAt,
			RevokedAt:        item.RevokedAt,
			RevokeReason:     item.RevokeReason,
		})
	}
	httpx.Success(ctx, pageResponse[productUserSessionResponse]{Items: views, Total: total, Page: currentPage.Page, PageSize: currentPage.PageSize}, "product user sessions loaded")
}

// RevokeSessions 强制下线指定用户的单个或全部在线设备会话。
func (s *ProductUserServer) RevokeSessions(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body productUserRevokeSessionsRequest
	_ = ctx.ShouldBindJSON(&body)
	targetID := id(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	if err := s.users.RevokeSessions(ctx.Request.Context(), prod.ID, targetID, body.SessionID, productUserActor(ctx)); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"revoked": true}, "product user sessions revoked")
}
