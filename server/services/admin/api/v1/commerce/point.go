package commerce

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	sharedmodel "project.com/model"
	"project.com/pkg/httpx"
	"project.com/services/admin/api/v1/httpkit"
	"project.com/services/admin/model"
)

// PointService 定义管理端会员积分设置、用户积分批次查看、手动发分/核减、操作单排查重推与按年流水检索窄业务接口。
type PointService interface {
	GetSetting(ctx context.Context, productID int) (model.AdminPointSetting, error)
	UpdateSetting(ctx context.Context, productID, adminID int, value model.AdminPointSetting) (model.AdminPointSetting, error)
	GetUserPoints(ctx context.Context, productID, userID int, query model.AdminUserPointsQuery) (model.AdminUserPointsDetail, error)
	GrantByAdmin(ctx context.Context, productID int, input model.AdminPointGrantInput) (sharedmodel.PointAmount, model.AdminUserPointsDetail, error)
	DeductByAdmin(ctx context.Context, productID int, input model.AdminPointDeductInput) (string, sharedmodel.PointAmount, model.AdminUserPointsDetail, error)
	ListLogs(ctx context.Context, productID int, filter model.AdminPointLogFilter, page model.Page) ([]model.AdminPointLogItem, int, error)
	ListOps(ctx context.Context, productID int, filter model.AdminPointOpFilter, page model.Page) ([]model.AdminPointOpItem, int, error)
	RequeueOp(ctx context.Context, productID int, productKey, queueMode string, opID int, requestID string) (model.AdminPointOpItem, error)
}

type updatePointSettingRequest struct {
	ActivityMaxPoints  sharedmodel.PointAmount `json:"activityMaxPoints"`
	ActivityExpireDays int                     `json:"activityExpireDays"`
}

type adminGrantPointRequest struct {
	UserID     int                     `json:"userId"`
	PointType  int                     `json:"pointType"`
	BizType    int                     `json:"bizType"`
	Points     sharedmodel.PointAmount `json:"points"`
	ExpireDays int                     `json:"expireDays"`
	Remark     string                  `json:"remark"`
}

type adminDeductPointRequest struct {
	UserID       int                     `json:"userId"`
	Points       sharedmodel.PointAmount `json:"points"`
	AllowPartial bool                    `json:"allowPartial"`
	Remark       string                  `json:"remark"`
}

// PointServer 处理管理端产品积分规则设置、用户积分明细查看、手动发分与按年流水查询 HTTP 接口。
type PointServer struct {
	points PointService
}

// NewPointServer 创建管理端会员积分 HTTP Handler。
func NewPointServer(points PointService) *PointServer {
	return &PointServer{points: points}
}

// GetSetting 获取当前产品的活动积分上限与有效天数设置。
func (s *PointServer) GetSetting(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	res, err := s.points.GetSetting(ctx.Request.Context(), prod.ID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, res, "points setting loaded")
}

// UpdateSetting 更新当前产品的活动积分上限（支持 2 位小数）与有效天数设置。
func (s *PointServer) UpdateSetting(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	var body updatePointSettingRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		writePointPrecisionError(ctx, err)
		return
	}
	res, err := s.points.UpdateSetting(ctx.Request.Context(), prod.ID, currentPrincipal(ctx).AdminID, model.AdminPointSetting{
		ActivityMaxPoints:  body.ActivityMaxPoints,
		ActivityExpireDays: body.ActivityExpireDays,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, res, "points setting updated")
}

// GetUserPoints 查询指定用户在当前产品下的实时积分汇总与分页批次列表。
func (s *PointServer) GetUserPoints(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	userID := parsePathID(ctx)
	if userID <= 0 {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "用户 ID 必须为正整数")
		return
	}
	includeInactive := strings.EqualFold(strings.TrimSpace(ctx.Query("includeInactive")), "true") || strings.TrimSpace(ctx.Query("includeInactive")) == "1"
	page := parsePage(ctx)
	detail, err := s.points.GetUserPoints(ctx.Request.Context(), prod.ID, userID, model.AdminUserPointsQuery{
		IncludeInactive: includeInactive,
		Page:            page.Page,
		PageSize:        page.PageSize,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, detail, "user points loaded")
}

// GrantByAdmin 由管理员向指定用户发放永久、限时临时或活动积分，成功返回 HTTP 201。
func (s *PointServer) GrantByAdmin(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	var body adminGrantPointRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		writePointPrecisionError(ctx, err)
		return
	}
	actual, detail, err := s.points.GrantByAdmin(ctx.Request.Context(), prod.ID, model.AdminPointGrantInput{
		UserID:          body.UserID,
		PointType:       body.PointType,
		BizType:         body.BizType,
		Points:          body.Points,
		ExpireDays:      body.ExpireDays,
		Remark:          body.Remark,
		OperatorAdminID: currentPrincipal(ctx).AdminID,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, strconv.Itoa(body.UserID))
	httpx.Created(ctx, struct {
		ActualPoints sharedmodel.PointAmount     `json:"actualPoints"`
		UserPoints   model.AdminUserPointsDetail `json:"userPoints"`
	}{ActualPoints: actual, UserPoints: detail}, "points granted")
}

// DeductByAdmin 由管理员手动核减/冲正指定用户积分（支持可选扣尽剩余可用积分），成功返回 HTTP 201。
func (s *PointServer) DeductByAdmin(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	var body adminDeductPointRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		writePointPrecisionError(ctx, err)
		return
	}
	opNo, actual, detail, err := s.points.DeductByAdmin(ctx.Request.Context(), prod.ID, model.AdminPointDeductInput{
		UserID:          body.UserID,
		Points:          body.Points,
		AllowPartial:    body.AllowPartial,
		Remark:          body.Remark,
		OperatorAdminID: currentPrincipal(ctx).AdminID,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, strconv.Itoa(body.UserID))
	httpx.Created(ctx, struct {
		OpNo            string                      `json:"opNo"`
		RequestedPoints sharedmodel.PointAmount     `json:"requestedPoints"`
		ActualPoints    sharedmodel.PointAmount     `json:"actualPoints"`
		UserPoints      model.AdminUserPointsDetail `json:"userPoints"`
	}{
		OpNo:            opNo,
		RequestedPoints: body.Points,
		ActualPoints:    actual,
		UserPoints:      detail,
	}, "points deducted")
}

// ListOps 分页查询当前产品子库的积分操作凭证（排查 Pending 滞留、Failed 失败与 Frozen 冻结单）。
func (s *PointServer) ListOps(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	userID, _ := strconv.Atoi(strings.TrimSpace(ctx.Query("userId")))
	opType, _ := strconv.Atoi(strings.TrimSpace(ctx.Query("opType")))
	bizType, _ := strconv.Atoi(strings.TrimSpace(ctx.Query("bizType")))
	status, _ := strconv.Atoi(strings.TrimSpace(ctx.Query("status")))
	page := parsePage(ctx)
	items, total, err := s.points.ListOps(ctx.Request.Context(), prod.ID, model.AdminPointOpFilter{
		UserID:            userID,
		OpType:            opType,
		BizType:           bizType,
		Status:            status,
		IdempotencyKey:    strings.TrimSpace(ctx.Query("idempotencyKey")),
		RefIdempotencyKey: strings.TrimSpace(ctx.Query("refIdempotencyKey")),
	}, page)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, pageResponse[model.AdminPointOpItem]{
		Items: items, Total: total, Page: page.Page, PageSize: page.PageSize,
	}, "point ops loaded")
}

// RequeueOp 手动重推滞留处理中的异步积分操作单至队列。
func (s *PointServer) RequeueOp(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	opID := parsePathID(ctx)
	if opID <= 0 {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "操作单 ID 必须为正整数")
		return
	}
	reqID, _ := ctx.Get(httpx.RequestIDKey)
	reqIDStr, _ := reqID.(string)
	op, err := s.points.RequeueOp(ctx.Request.Context(), prod.ID, prod.Key, prod.QueueMode, opID, reqIDStr)
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, strconv.Itoa(op.ID))
	httpx.Success(ctx, op, "point op requeued")
}

// ListLogs 按年份/用户/业务类型/幂等键分页查询产品子库积分记录。
func (s *PointServer) ListLogs(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	userID, _ := strconv.Atoi(strings.TrimSpace(ctx.Query("userId")))
	year, _ := strconv.Atoi(strings.TrimSpace(ctx.Query("year")))
	bizType, _ := strconv.Atoi(strings.TrimSpace(ctx.Query("bizType")))
	direction, _ := strconv.Atoi(strings.TrimSpace(ctx.Query("direction")))
	page := parsePage(ctx)
	items, total, err := s.points.ListLogs(ctx.Request.Context(), prod.ID, model.AdminPointLogFilter{
		UserID:         userID,
		Year:           year,
		BizType:        bizType,
		Direction:      direction,
		IdempotencyKey: strings.TrimSpace(ctx.Query("idempotencyKey")),
	}, page)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, pageResponse[model.AdminPointLogItem]{
		Items: items, Total: total, Page: page.Page, PageSize: page.PageSize,
	}, "point logs loaded")
}

// writePointPrecisionError 将定点积分超 2 位小数精度报错与通用 JSON 格式错误区分输出。
func writePointPrecisionError(ctx *gin.Context, err error) {
	httpkit.WritePointBindError(ctx, err)
}
