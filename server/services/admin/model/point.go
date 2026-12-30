package model

import (
	"time"

	sharedmodel "project.com/model"
)

// AdminPointSetting 描述管理端读取与配置的产品活动积分上限与有效天数设置。
type AdminPointSetting struct {
	ActivityMaxPoints  sharedmodel.PointAmount `json:"activityMaxPoints"`
	ActivityExpireDays int                     `json:"activityExpireDays"`
}

// AdminUserPointBucket 描述管理端查看的单个用户积分批次记录（永久单行 / 活动单行 / 普通临时多条）。
type AdminUserPointBucket struct {
	ID             int                     `json:"id"`
	UserID         int                     `json:"userId"`
	PointType      int                     `json:"pointType"`
	PointTypeLabel string                  `json:"pointTypeLabel"`
	BizType        int                     `json:"bizType"`
	BizTypeLabel   string                  `json:"bizTypeLabel"`
	TotalPoints    sharedmodel.PointAmount `json:"totalPoints"`
	Balance        sharedmodel.PointAmount `json:"balance"`
	Frozen         sharedmodel.PointAmount `json:"frozen"`
	ExpireAt       *time.Time              `json:"expireAt,omitempty"`
	Status         int                     `json:"status"`
	SourceRef      string                  `json:"sourceRef,omitempty"`
	Remark         string                  `json:"remark,omitempty"`
	CreatedAt      time.Time               `json:"createdAt"`
	UpdatedAt      time.Time               `json:"updatedAt"`
}

// AdminUserPointsQuery 封装管理端查询用户积分批次明细时的筛选与分页参数。
type AdminUserPointsQuery struct {
	IncludeInactive bool
	Page            int
	PageSize        int
}

// AdminUserPointsDetail 描述管理端查看的单个用户积分汇总与分页批次明细。
type AdminUserPointsDetail struct {
	UserID             int                     `json:"userId"`
	AvailableBalance   sharedmodel.PointAmount `json:"availableBalance"`
	PermanentBalance   sharedmodel.PointAmount `json:"permanentBalance"`
	TemporaryBalance   sharedmodel.PointAmount `json:"temporaryBalance"`
	ActivityBalance    sharedmodel.PointAmount `json:"activityBalance"`
	FrozenBalance      sharedmodel.PointAmount `json:"frozenBalance"`
	PendingDeduct      sharedmodel.PointAmount `json:"pendingDeduct"`
	NearestExpireAt    *time.Time              `json:"nearestExpireAt,omitempty"`
	NearestExpirePoint sharedmodel.PointAmount `json:"nearestExpirePoints"`
	BucketTotal        int                     `json:"bucketTotal"`
	BucketPage         int                     `json:"bucketPage"`
	BucketPageSize     int                     `json:"bucketPageSize"`
	Buckets            []AdminUserPointBucket  `json:"buckets"`
}

// AdminPointDeductInput 封装管理员手动核减/冲正用户积分的参数（默认严格拦截，allowPartial=true 可扣尽净可用余额）。
type AdminPointDeductInput struct {
	UserID          int
	Points          sharedmodel.PointAmount
	AllowPartial    bool
	Remark          string
	OperatorAdminID int
}

// AdminPointOpAllocation 描述单笔积分操作凭证在具体批次上的拆桶快照视图。
type AdminPointOpAllocation struct {
	BucketID       int                     `json:"bucketId"`
	PointType      int                     `json:"pointType"`
	PointTypeLabel string                  `json:"pointTypeLabel"`
	BizType        int                     `json:"bizType"`
	BizTypeLabel   string                  `json:"bizTypeLabel"`
	Points         sharedmodel.PointAmount `json:"points"`
}

// AdminPointOpItem 描述管理端排查异步队列单、预冻结单与核减单的操作凭证视图。
type AdminPointOpItem struct {
	ID                int                      `json:"id"`
	OpNo              string                   `json:"opNo"`
	UserID            int                      `json:"userId"`
	OpType            int                      `json:"opType"`
	OpTypeName        string                   `json:"opTypeName"`
	BizType           int                      `json:"bizType"`
	BizTypeLabel      string                   `json:"bizTypeLabel"`
	IdempotencyKey    string                   `json:"idempotencyKey"`
	RefIdempotencyKey string                   `json:"refIdempotencyKey,omitempty"`
	Points            sharedmodel.PointAmount  `json:"points"`
	ActualPoints      sharedmodel.PointAmount  `json:"actualPoints"`
	RefundedPoints    sharedmodel.PointAmount  `json:"refundedPoints"`
	Status            int                      `json:"status"`
	StatusLabel       string                   `json:"statusLabel"`
	Allocations       []AdminPointOpAllocation `json:"allocations"`
	Scene             string                   `json:"scene,omitempty"`
	Remark            string                   `json:"remark,omitempty"`
	OperatorType      int                      `json:"operatorType"`
	OperatorID        int                      `json:"operatorId"`
	CreatedAt         time.Time                `json:"createdAt"`
	CompletedAt       *time.Time               `json:"completedAt,omitempty"`
}

// AdminPointOpFilter 封装管理端多维检索 user_point_ops 的筛选条件。
type AdminPointOpFilter struct {
	UserID            int
	OpType            int
	BizType           int
	Status            int
	IdempotencyKey    string
	RefIdempotencyKey string
}

// AdminPointGrantInput 封装管理员手动向用户发放积分的参数（支持永久、限时临时与活动积分，兼容 2 位小数）。
type AdminPointGrantInput struct {
	UserID          int
	PointType       int
	BizType         int
	Points          sharedmodel.PointAmount
	ExpireDays      int
	Remark          string
	OperatorAdminID int
}

// AdminPointLogItem 描述管理端按年检索的积分变动流水记录。
type AdminPointLogItem struct {
	Year               int                     `json:"year"`
	ID                 int                     `json:"id"`
	UserID             int                     `json:"userId"`
	OpID               int                     `json:"opId"`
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
	OperatorType       int                     `json:"operatorType"`
	OperatorID         int                     `json:"operatorId"`
	CreatedAt          time.Time               `json:"createdAt"`
}

// AdminPointLogFilter 封装管理端检索积分年度分表的筛选条件。
type AdminPointLogFilter struct {
	UserID         int
	Year           int
	BizType        int
	Direction      int
	IdempotencyKey string
}
