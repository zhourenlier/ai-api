package v1

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	sharedmodel "project.com/model"
	"project.com/pkg/httpx"
	"project.com/services/api/model"
)

// PointService 定义用户端积分只读查询与内部子系统队列扣退/发放及两阶段预冻结/结算/解冻窄业务接口。
type PointService interface {
	GetMySummary(ctx context.Context, target model.ProductTarget, userID int) (model.ClientPointSummary, error)
	ListMyLogs(ctx context.Context, target model.ProductTarget, userID int, filter model.ClientPointLogFilter) (model.ClientPointLogPage, error)
	Deduct(ctx context.Context, target model.ProductTarget, input model.PointDeductInput) (model.PointOpBrief, error)
	Refund(ctx context.Context, target model.ProductTarget, input model.PointRefundInput) (model.PointOpBrief, error)
	Grant(ctx context.Context, target model.ProductTarget, input model.PointGrantInput) (model.PointOpBrief, error)
	Freeze(ctx context.Context, target model.ProductTarget, input model.PointFreezeInput) (model.PointOpBrief, error)
	Settle(ctx context.Context, target model.ProductTarget, input model.PointSettleInput) (model.PointOpBrief, error)
	Unfreeze(ctx context.Context, target model.ProductTarget, input model.PointUnfreezeInput) (model.PointOpBrief, error)
	GetOpStatus(ctx context.Context, target model.ProductTarget, userID, opType int, key string) (model.PointOpBrief, error)
}

type pointDeductRequest struct {
	IdempotencyKey string                  `json:"idempotencyKey"`
	Points         sharedmodel.PointAmount `json:"points"`
	Scene          string                  `json:"scene"`
	Remark         string                  `json:"remark"`
}

type pointRefundRequest struct {
	IdempotencyKey       string                  `json:"idempotencyKey"`
	DeductIdempotencyKey string                  `json:"deductIdempotencyKey"`
	Points               sharedmodel.PointAmount `json:"points"`
	Remark               string                  `json:"remark"`
}

type pointGrantRequest struct {
	IdempotencyKey string                  `json:"idempotencyKey"`
	PointType      int                     `json:"pointType"`
	BizType        int                     `json:"bizType"`
	Points         sharedmodel.PointAmount `json:"points"`
	ExpireDays     int                     `json:"expireDays"`
	Scene          string                  `json:"scene"`
	Remark         string                  `json:"remark"`
}

type pointFreezeRequest struct {
	IdempotencyKey string                  `json:"idempotencyKey"`
	Points         sharedmodel.PointAmount `json:"points"`
	Scene          string                  `json:"scene"`
	Remark         string                  `json:"remark"`
}

type pointSettleRequest struct {
	IdempotencyKey       string                  `json:"idempotencyKey"`
	FreezeIdempotencyKey string                  `json:"freezeIdempotencyKey"`
	Points               sharedmodel.PointAmount `json:"points"`
	Scene                string                  `json:"scene"`
	Remark               string                  `json:"remark"`
}

type pointUnfreezeRequest struct {
	IdempotencyKey       string `json:"idempotencyKey"`
	FreezeIdempotencyKey string `json:"freezeIdempotencyKey"`
	Remark               string `json:"remark"`
}

// PointServer 处理用户端积分余额/流水查询以及内部子系统幂等扣减、回退与发放接口。
type PointServer struct {
	points PointService
}

// NewPointServer 创建用户端会员积分 HTTP Handler。
func NewPointServer(points PointService) *PointServer {
	return &PointServer{points: points}
}

// MySummary 查询当前登录用户在当前产品下的实时积分汇总（支持 2 位小数）。
func (s *PointServer) MySummary(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	res, err := s.points.GetMySummary(ctx.Request.Context(), prod, principal.UserID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, res, "points summary loaded")
}

// ListMyLogs 分页查询当前登录用户的积分变动流水（支持按 year 裁剪年度分区）。
func (s *PointServer) ListMyLogs(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	year, _ := strconv.Atoi(strings.TrimSpace(ctx.Query("year")))
	bizType, _ := strconv.Atoi(strings.TrimSpace(ctx.Query("bizType")))
	direction, _ := strconv.Atoi(strings.TrimSpace(ctx.Query("direction")))
	page, pageSize := httpx.ParsePage(ctx)
	pageRes, err := s.points.ListMyLogs(ctx.Request.Context(), prod, principal.UserID, model.ClientPointLogFilter{
		Year:      year,
		BizType:   bizType,
		Direction: direction,
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct {
		Items             []model.ClientPointLogItem `json:"items"`
		Total             int                        `json:"total"`
		Page              int                        `json:"page"`
		PageSize          int                        `json:"pageSize"`
		ResolvedYear      int                        `json:"resolvedYear"`
		PrevYearAvailable bool                       `json:"prevYearAvailable"`
	}{
		Items:             pageRes.Items,
		Total:             pageRes.Total,
		Page:              page,
		PageSize:          pageSize,
		ResolvedYear:      pageRes.ResolvedYear,
		PrevYearAvailable: pageRes.PrevYearAvailable,
	}, "point logs loaded")
}

// Deduct 仅限内部 sysKey 调用：幂等受理扣减积分并推入独立 points 队列，返回简洁积分操作结果。
func (s *PointServer) Deduct(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	var body pointDeductRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		writePointBindError(ctx, err)
		return
	}
	reqID, _ := ctx.Get(httpx.RequestIDKey)
	reqIDStr, _ := reqID.(string)
	res, err := s.points.Deduct(ctx.Request.Context(), prod, model.PointDeductInput{
		UserID:         principal.UserID,
		IdempotencyKey: body.IdempotencyKey,
		Points:         body.Points,
		Scene:          body.Scene,
		Remark:         body.Remark,
		RequestID:      reqIDStr,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, res, "points deduct accepted")
}

// Refund 仅限内部 sysKey 调用：幂等受理原路回退积分并推入独立 points 队列，返回简洁积分操作结果。
func (s *PointServer) Refund(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	var body pointRefundRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		writePointBindError(ctx, err)
		return
	}
	reqID, _ := ctx.Get(httpx.RequestIDKey)
	reqIDStr, _ := reqID.(string)
	res, err := s.points.Refund(ctx.Request.Context(), prod, model.PointRefundInput{
		UserID:               principal.UserID,
		IdempotencyKey:       body.IdempotencyKey,
		DeductIdempotencyKey: body.DeductIdempotencyKey,
		Points:               body.Points,
		Remark:               body.Remark,
		RequestID:            reqIDStr,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, res, "points refund accepted")
}

// Grant 仅限内部 sysKey 调用：幂等受理活动积分或临时/永久积分发放并推入独立 points 队列。
func (s *PointServer) Grant(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	var body pointGrantRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		writePointBindError(ctx, err)
		return
	}
	reqID, _ := ctx.Get(httpx.RequestIDKey)
	reqIDStr, _ := reqID.(string)
	res, err := s.points.Grant(ctx.Request.Context(), prod, model.PointGrantInput{
		UserID:         principal.UserID,
		IdempotencyKey: body.IdempotencyKey,
		PointType:      body.PointType,
		BizType:        body.BizType,
		Points:         body.Points,
		ExpireDays:     body.ExpireDays,
		Scene:          body.Scene,
		Remark:         body.Remark,
		RequestID:      reqIDStr,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, res, "points grant accepted")
}

// Freeze 仅限内部 sysKey 调用：幂等执行两阶段桶级预冻结积分（不产生消费流水）。
func (s *PointServer) Freeze(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	var body pointFreezeRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		writePointBindError(ctx, err)
		return
	}
	res, err := s.points.Freeze(ctx.Request.Context(), prod, model.PointFreezeInput{
		UserID:         principal.UserID,
		IdempotencyKey: body.IdempotencyKey,
		Points:         body.Points,
		Scene:          body.Scene,
		Remark:         body.Remark,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, res, "points frozen")
}

// Settle 仅限内部 sysKey 调用：幂等按实消耗确认结算预冻结单并释放未用差额。
func (s *PointServer) Settle(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	var body pointSettleRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		writePointBindError(ctx, err)
		return
	}
	res, err := s.points.Settle(ctx.Request.Context(), prod, model.PointSettleInput{
		UserID:               principal.UserID,
		IdempotencyKey:       body.IdempotencyKey,
		FreezeIdempotencyKey: body.FreezeIdempotencyKey,
		Points:               body.Points,
		Scene:                body.Scene,
		Remark:               body.Remark,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, res, "points freeze settled")
}

// Unfreeze 仅限内部 sysKey 调用：幂等全额取消解冻预冻结单（零消费流水污染）。
func (s *PointServer) Unfreeze(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	var body pointUnfreezeRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		writePointBindError(ctx, err)
		return
	}
	res, err := s.points.Unfreeze(ctx.Request.Context(), prod, model.PointUnfreezeInput{
		UserID:               principal.UserID,
		IdempotencyKey:       body.IdempotencyKey,
		FreezeIdempotencyKey: body.FreezeIdempotencyKey,
		Remark:               body.Remark,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, res, "points unfrozen")
}

// GetOp 仅限内部 sysKey 调用：按 opType 与 idempotencyKey 查询单笔积分操作最终状态。
func (s *PointServer) GetOp(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	opType, _ := strconv.Atoi(strings.TrimSpace(ctx.Query("opType")))
	key := strings.TrimSpace(ctx.Query("idempotencyKey"))
	res, err := s.points.GetOpStatus(ctx.Request.Context(), prod, principal.UserID, opType, key)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, res, "point op loaded")
}

// writePointBindError 将定点积分小数精度超限与通用 JSON 参数解析错误区分映射为清晰业务码。
func writePointBindError(ctx *gin.Context, err error) {
	if errors.Is(err, sharedmodel.ErrInvalidPointsPrecision) {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_POINTS_PRECISION", "积分最多支持 2 位小数")
		return
	}
	if errors.Is(err, sharedmodel.ErrPointsOutOfRange) {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "积分数值超出允许范围")
		return
	}
	httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
}
