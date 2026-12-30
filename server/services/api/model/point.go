package model

import (
	"time"

	sharedmodel "project.com/model"
)

// ClientPointSummary 描述客户端用户的实时积分汇总视图（兼容 2 位小数）。
type ClientPointSummary struct {
	AvailableBalance   sharedmodel.PointAmount `json:"availableBalance"`
	PermanentBalance   sharedmodel.PointAmount `json:"permanentBalance"`
	TemporaryBalance   sharedmodel.PointAmount `json:"temporaryBalance"`
	ActivityBalance    sharedmodel.PointAmount `json:"activityBalance"`
	FrozenBalance      sharedmodel.PointAmount `json:"frozenBalance"`
	PendingDeduct      sharedmodel.PointAmount `json:"pendingDeduct"`
	NearestExpireAt    *time.Time              `json:"nearestExpireAt,omitempty"`
	NearestExpirePoint sharedmodel.PointAmount `json:"nearestExpirePoints"`
}

// ClientPointLogItem 描述客户端积分年度账单单条记录视图。
type ClientPointLogItem struct {
	Year               int                     `json:"year"`
	ID                 int                     `json:"id"`
	BucketID           int                     `json:"bucketId"`
	PointType          int                     `json:"pointType"`
	PointTypeLabel     string                  `json:"pointTypeLabel"`
	BizType            int                     `json:"bizType"`
	BizTypeLabel       string                  `json:"bizTypeLabel"`
	Direction          int                     `json:"direction"`
	Points             sharedmodel.PointAmount `json:"points"`
	BucketBalanceAfter sharedmodel.PointAmount `json:"bucketBalanceAfter"`
	IdempotencyKey     string                  `json:"idempotencyKey,omitempty"`
	Scene              string                  `json:"scene,omitempty"`
	Remark             string                  `json:"remark,omitempty"`
	CreatedAt          time.Time               `json:"createdAt"`
}

// ClientPointLogFilter 封装客户端查询个人积分流水的筛选条件。
type ClientPointLogFilter struct {
	Year      int
	BizType   int
	Direction int
	Page      int
	PageSize  int
}

// PointDeductInput 封装内部子系统发起幂等扣减积分的业务参数。
type PointDeductInput struct {
	UserID         int
	IdempotencyKey string
	Points         sharedmodel.PointAmount
	Scene          string
	Remark         string
	RequestID      string
}

// PointRefundInput 封装内部子系统发起幂等原路回退积分的业务参数（Points 为 0 表示整笔退回剩余可退积分）。
type PointRefundInput struct {
	UserID               int
	IdempotencyKey       string
	DeductIdempotencyKey string
	Points               sharedmodel.PointAmount
	Remark               string
	RequestID            string
}

// PointGrantInput 封装内部子系统发起幂等发放积分（活动积分/临时积分/永久积分）的业务参数。
type PointGrantInput struct {
	UserID         int
	IdempotencyKey string
	PointType      int
	BizType        int
	Points         sharedmodel.PointAmount
	ExpireDays     int
	Scene          string
	Remark         string
	RequestID      string
}

// ClientPointLogPage 描述客户端跨年无缝分页或单年表积分流水的分页响应结构。
type ClientPointLogPage struct {
	Items             []ClientPointLogItem `json:"items"`
	Total             int                  `json:"total"`
	ResolvedYear      int                  `json:"resolvedYear"`
	PrevYearAvailable bool                 `json:"prevYearAvailable"`
}

// PointFreezeInput 封装内部子系统发起两阶段预冻结积分的业务参数。
type PointFreezeInput struct {
	UserID         int
	IdempotencyKey string
	Points         sharedmodel.PointAmount
	Scene          string
	Remark         string
}

// PointSettleInput 封装内部子系统按实消耗确认结算预冻结单的业务参数（Points 允许为 0 表示零消耗释放）。
type PointSettleInput struct {
	UserID               int
	IdempotencyKey       string
	FreezeIdempotencyKey string
	Points               sharedmodel.PointAmount
	Scene                string
	Remark               string
}

// PointUnfreezeInput 封装内部子系统取消解冻预冻结单的业务参数。
type PointUnfreezeInput struct {
	UserID               int
	IdempotencyKey       string
	FreezeIdempotencyKey string
	Remark               string
}

// PointOpBrief 描述扣减、回退、发放或预冻结/结算/解冻积分的极简操作响应数据。
type PointOpBrief struct {
	OpNo             string                  `json:"opNo"`
	IdempotencyKey   string                  `json:"idempotencyKey"`
	OpType           string                  `json:"opType"`
	Points           sharedmodel.PointAmount `json:"points"`
	ActualPoints     sharedmodel.PointAmount `json:"actualPoints"`
	AvailableBalance sharedmodel.PointAmount `json:"availableBalance"`
	FrozenBalance    sharedmodel.PointAmount `json:"frozenBalance"`
	Status           int                     `json:"status"`
}
