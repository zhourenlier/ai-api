package commerce

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/api/internal/repository"
	"project.com/services/api/model"
)

const userPointsSummaryCacheTTL = 15 * time.Second

// PointUsecase 承载用户端积分余额查询、跨年流水查询及受信任内部子系统扣退发放与两阶段预冻结/结算/解冻业务用例。
type PointUsecase struct {
	points    repository.PointRepository
	publisher OrderEventPublisher
	cache     *redisx.Cache
	metrics   *observability.Metrics
	logger    *slog.Logger
}

// NewPointUsecase 创建用户端会员积分业务用例。
func NewPointUsecase(
	points repository.PointRepository,
	publisher OrderEventPublisher,
	cache *redisx.Cache,
	metrics *observability.Metrics,
	logger *slog.Logger,
) *PointUsecase {
	if logger == nil {
		logger = slog.Default()
	}
	return &PointUsecase{points: points, publisher: publisher, cache: cache, metrics: metrics, logger: logger}
}

// GetMySummary 返回当前用户在当前产品下的实时积分汇总（含短 TTL Redis 读缓存与异常自动降级）。
func (u *PointUsecase) GetMySummary(ctx context.Context, target model.ProductTarget, userID int) (model.ClientPointSummary, error) {
	if userID <= 0 {
		return model.ClientPointSummary{}, model.NewError(model.ErrorUnauthorized, "UNAUTHORIZED", "请先登录后再查询积分")
	}
	key := rediskeys.UserPointsSummary(target.ID, userID)
	if u.cache != nil {
		if raw, err := u.cache.GetBytes(ctx, key); err == nil {
			var cached model.ClientPointSummary
			if jsonErr := json.Unmarshal(raw, &cached); jsonErr == nil {
				if cached.NearestExpireAt == nil || cached.NearestExpireAt.After(time.Now().UTC()) {
					return cached, nil
				}
			}
		}
	}
	summary, err := u.points.GetSummary(ctx, target.ID, userID, time.Now().UTC())
	if err != nil {
		return model.ClientPointSummary{}, err
	}
	if u.cache != nil {
		ttl := userPointsSummaryCacheTTL
		if summary.NearestExpireAt != nil {
			if remain := time.Until(*summary.NearestExpireAt); remain > 0 && remain < ttl {
				ttl = remain
			}
		}
		_ = u.cache.SetJSON(ctx, key, summary, ttl)
	}
	return summary, nil
}

// ListMyLogs 按跨年无缝视图或指定年份分页查询当前用户的积分变动记录。
func (u *PointUsecase) ListMyLogs(ctx context.Context, target model.ProductTarget, userID int, filter model.ClientPointLogFilter) (model.ClientPointLogPage, error) {
	if userID <= 0 {
		return model.ClientPointLogPage{}, model.NewError(model.ErrorUnauthorized, "UNAUTHORIZED", "请先登录后再查询积分记录")
	}
	return u.points.ListLogs(ctx, target.ID, userID, filter)
}

// Deduct 幂等受理扣积分请求：预占在途额度防并发超扣，并推送至独立 points 队列异步拆桶落账，返回简洁结果。
func (u *PointUsecase) Deduct(ctx context.Context, target model.ProductTarget, input model.PointDeductInput) (model.PointOpBrief, error) {
	if !sharedmodel.IsValidPointIdempotencyKey(input.IdempotencyKey) {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_IDEMPOTENCY_KEY", "幂等字符格式无效（需 1~128 位字母、数字或 _.:-）")
	}
	if input.Points.Centi() <= 0 {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "扣减积分必须大于等于 0.01")
	}
	if err := validatePointSceneRemark(input.Scene, input.Remark); err != nil {
		return model.PointOpBrief{}, err
	}
	rec, err := u.points.EnqueueDeduct(ctx, target.ID, repository.PointDeductEnqueueInput{
		UserID:         input.UserID,
		IdempotencyKey: strings.TrimSpace(input.IdempotencyKey),
		PointsCenti:    input.Points.Centi(),
		Scene:          strings.TrimSpace(input.Scene),
		Remark:         strings.TrimSpace(input.Remark),
		OperatorType:   sharedmodel.PointOperatorSystem,
		Now:            time.Now().UTC(),
	})
	if err != nil {
		return model.PointOpBrief{}, err
	}
	if shouldPublishPointOp(rec) {
		u.publishPointOp(ctx, target, input.UserID, rec, input.RequestID)
	}
	if !rec.Duplicate {
		u.metrics.Increment(observability.PointOpsEnqueued)
		u.invalidateSummaryCache(ctx, target.ID, input.UserID)
	}
	return briefFromRecord(rec), nil
}

// Refund 幂等受理回退积分请求：核验原扣费单与可退额度并推送至独立 points 队列原路退回，返回简洁结果。
func (u *PointUsecase) Refund(ctx context.Context, target model.ProductTarget, input model.PointRefundInput) (model.PointOpBrief, error) {
	if !sharedmodel.IsValidPointIdempotencyKey(input.IdempotencyKey) || !sharedmodel.IsValidPointIdempotencyKey(input.DeductIdempotencyKey) {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_IDEMPOTENCY_KEY", "回退幂等字符与原扣费幂等字符均不能为空且格式须合法")
	}
	if err := validatePointSceneRemark("", input.Remark); err != nil {
		return model.PointOpBrief{}, err
	}
	rec, err := u.points.EnqueueRefund(ctx, target.ID, repository.PointRefundEnqueueInput{
		UserID:               input.UserID,
		IdempotencyKey:       strings.TrimSpace(input.IdempotencyKey),
		DeductIdempotencyKey: strings.TrimSpace(input.DeductIdempotencyKey),
		PointsCenti:          input.Points.Centi(),
		Remark:               strings.TrimSpace(input.Remark),
		OperatorType:         sharedmodel.PointOperatorSystem,
		Now:                  time.Now().UTC(),
	})
	if err != nil {
		return model.PointOpBrief{}, err
	}
	if shouldPublishPointOp(rec) {
		u.publishPointOp(ctx, target, input.UserID, rec, input.RequestID)
	}
	if !rec.Duplicate {
		u.metrics.Increment(observability.PointOpsEnqueued)
		u.invalidateSummaryCache(ctx, target.ID, input.UserID)
	}
	return briefFromRecord(rec), nil
}

// Grant 幂等受理业务子系统发放积分请求（支持活动积分封顶续期、临时积分与永久积分），推送至独立 points 队列处理。
func (u *PointUsecase) Grant(ctx context.Context, target model.ProductTarget, input model.PointGrantInput) (model.PointOpBrief, error) {
	if !sharedmodel.IsValidPointIdempotencyKey(input.IdempotencyKey) {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_IDEMPOTENCY_KEY", "幂等字符格式无效")
	}
	if input.Points.Centi() <= 0 {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "发放积分必须大于等于 0.01")
	}
	if !sharedmodel.IsValidPointGrantBizType(input.BizType) {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "不支持的积分发放业务类型")
	}
	pointType := input.PointType
	if input.BizType == sharedmodel.PointBizActivity {
		pointType = sharedmodel.PointTypeTemporary
	}
	if !sharedmodel.IsValidPointType(pointType) {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "积分类型仅支持 1(永久) 或 2(临时)")
	}
	if pointType == sharedmodel.PointTypeTemporary && input.BizType != sharedmodel.PointBizActivity && input.ExpireDays <= 0 {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "普通临时积分必须指定大于 0 的有效天数")
	}
	if err := validatePointSceneRemark(input.Scene, input.Remark); err != nil {
		return model.PointOpBrief{}, err
	}
	rec, err := u.points.EnqueueGrant(ctx, target.ID, repository.PointGrantEnqueueInput{
		UserID:         input.UserID,
		IdempotencyKey: strings.TrimSpace(input.IdempotencyKey),
		PointType:      pointType,
		BizType:        input.BizType,
		PointsCenti:    input.Points.Centi(),
		ExpireDays:     input.ExpireDays,
		Scene:          strings.TrimSpace(input.Scene),
		Remark:         strings.TrimSpace(input.Remark),
		OperatorType:   sharedmodel.PointOperatorSystem,
		Now:            time.Now().UTC(),
	})
	if err != nil {
		return model.PointOpBrief{}, err
	}
	if shouldPublishPointOp(rec) {
		u.publishPointOp(ctx, target, input.UserID, rec, input.RequestID)
	}
	if !rec.Duplicate {
		u.metrics.Increment(observability.PointOpsEnqueued)
		u.invalidateSummaryCache(ctx, target.ID, input.UserID)
	}
	return briefFromRecord(rec), nil
}

// Freeze 幂等执行两阶段桶级预冻结积分（不写消费流水，支持并发安全预占）。
func (u *PointUsecase) Freeze(ctx context.Context, target model.ProductTarget, input model.PointFreezeInput) (model.PointOpBrief, error) {
	if !sharedmodel.IsValidPointIdempotencyKey(input.IdempotencyKey) {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_IDEMPOTENCY_KEY", "幂等字符格式无效")
	}
	if input.Points.Centi() <= 0 {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "预冻结积分必须大于等于 0.01")
	}
	if err := validatePointSceneRemark(input.Scene, input.Remark); err != nil {
		return model.PointOpBrief{}, err
	}
	rec, err := u.points.Freeze(ctx, target.ID, repository.PointFreezeRepoInput{
		UserID:         input.UserID,
		IdempotencyKey: strings.TrimSpace(input.IdempotencyKey),
		PointsCenti:    input.Points.Centi(),
		Scene:          strings.TrimSpace(input.Scene),
		Remark:         strings.TrimSpace(input.Remark),
		OperatorType:   sharedmodel.PointOperatorSystem,
		Now:            time.Now().UTC(),
	})
	if err != nil {
		return model.PointOpBrief{}, err
	}
	if !rec.Duplicate {
		u.metrics.Increment(observability.PointOpsSucceeded)
		u.invalidateSummaryCache(ctx, target.ID, input.UserID)
	}
	return briefFromRecord(rec), nil
}

// Settle 幂等按实际消耗结算两阶段预冻结单（允许 actualPoints=0 零消耗释放，超出原冻结额明确拦截）。
func (u *PointUsecase) Settle(ctx context.Context, target model.ProductTarget, input model.PointSettleInput) (model.PointOpBrief, error) {
	if !sharedmodel.IsValidPointIdempotencyKey(input.IdempotencyKey) || !sharedmodel.IsValidPointIdempotencyKey(input.FreezeIdempotencyKey) {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_IDEMPOTENCY_KEY", "结算幂等字符与原冻结幂等字符均不能为空且格式须合法")
	}
	if input.Points.Centi() < 0 {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "实际结算积分不能为负数")
	}
	if err := validatePointSceneRemark(input.Scene, input.Remark); err != nil {
		return model.PointOpBrief{}, err
	}
	rec, err := u.points.SettleFreeze(ctx, target.ID, repository.PointSettleRepoInput{
		UserID:               input.UserID,
		IdempotencyKey:       strings.TrimSpace(input.IdempotencyKey),
		FreezeIdempotencyKey: strings.TrimSpace(input.FreezeIdempotencyKey),
		PointsCenti:          input.Points.Centi(),
		Scene:                strings.TrimSpace(input.Scene),
		Remark:               strings.TrimSpace(input.Remark),
		OperatorType:         sharedmodel.PointOperatorSystem,
		Now:                  time.Now().UTC(),
	})
	if err != nil {
		return model.PointOpBrief{}, err
	}
	if !rec.Duplicate {
		u.metrics.Increment(observability.PointOpsSucceeded)
		u.invalidateSummaryCache(ctx, target.ID, input.UserID)
	}
	return briefFromRecord(rec), nil
}

// Unfreeze 幂等全额取消解冻两阶段预冻结单（零消费流水污染）。
func (u *PointUsecase) Unfreeze(ctx context.Context, target model.ProductTarget, input model.PointUnfreezeInput) (model.PointOpBrief, error) {
	if !sharedmodel.IsValidPointIdempotencyKey(input.IdempotencyKey) || !sharedmodel.IsValidPointIdempotencyKey(input.FreezeIdempotencyKey) {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_IDEMPOTENCY_KEY", "解冻幂等字符与原冻结幂等字符均不能为空且格式须合法")
	}
	if err := validatePointSceneRemark("", input.Remark); err != nil {
		return model.PointOpBrief{}, err
	}
	rec, err := u.points.Unfreeze(ctx, target.ID, repository.PointUnfreezeRepoInput{
		UserID:               input.UserID,
		IdempotencyKey:       strings.TrimSpace(input.IdempotencyKey),
		FreezeIdempotencyKey: strings.TrimSpace(input.FreezeIdempotencyKey),
		Remark:               strings.TrimSpace(input.Remark),
		OperatorType:         sharedmodel.PointOperatorSystem,
		Now:                  time.Now().UTC(),
	})
	if err != nil {
		return model.PointOpBrief{}, err
	}
	if !rec.Duplicate {
		u.metrics.Increment(observability.PointOpsSucceeded)
		u.invalidateSummaryCache(ctx, target.ID, input.UserID)
	}
	return briefFromRecord(rec), nil
}

// GetOpStatus 按全表唯一幂等键（及可选 opType 过滤）查询单笔积分异步操作的当前状态与最终生效值。
func (u *PointUsecase) GetOpStatus(ctx context.Context, target model.ProductTarget, userID, opType int, key string) (model.PointOpBrief, error) {
	if !sharedmodel.IsValidPointIdempotencyKey(key) {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_IDEMPOTENCY_KEY", "幂等字符格式无效")
	}
	if opType != 0 && !sharedmodel.IsValidPointOpType(opType) {
		return model.PointOpBrief{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "opType 仅支持 1~6")
	}
	return u.points.GetOpByIdempotencyKey(ctx, target.ID, userID, opType, key, time.Now().UTC())
}

// publishPointOp 将积分操作凭证投递至独立 points 队列，投递失败由 Publisher 自动落主库 Outbox 补发。
func (u *PointUsecase) publishPointOp(ctx context.Context, target model.ProductTarget, userID int, rec repository.PointOpEnqueueRecord, requestID string) {
	if u.publisher == nil {
		return
	}
	evt, err := messaging.NewProductEvent(messaging.EventPointsOperationRequested, target.ID, requestID, messaging.PointsOperationPayload{
		OpID:           rec.OpID,
		OpNo:           rec.OpNo,
		UserID:         userID,
		OpType:         rec.OpType,
		IdempotencyKey: rec.IdempotencyKey,
	})
	if err != nil {
		u.logger.Warn("build points operation event failed", "op_no", rec.OpNo, "error", err)
		return
	}
	if pubErr := u.publisher.Publish(ctx, evt, target.QueueMode, target.Key); pubErr != nil {
		u.logger.Warn("publish points operation event failed (outbox fallback active)", "op_no", rec.OpNo, "error", pubErr)
	}
}

// invalidateSummaryCache 在受理积分变动后主动失效用户积分汇总缓存。
func (u *PointUsecase) invalidateSummaryCache(ctx context.Context, productID, userID int) {
	if u.cache == nil || userID <= 0 {
		return
	}
	_ = u.cache.DeleteDetached(ctx, 2*time.Second, rediskeys.UserPointsSummary(productID, userID))
}

// shouldPublishPointOp 判断是否需要向 MQ 推送积分操作消息：新单立即推送；幂等重试若已滞留满 2 秒仍为 Pending 则补推自愈。
func shouldPublishPointOp(rec repository.PointOpEnqueueRecord) bool {
	if !rec.Duplicate {
		return true
	}
	return rec.Status == sharedmodel.PointOpStatusPending &&
		!rec.CreatedAt.IsZero() &&
		time.Since(rec.CreatedAt) >= 2*time.Second
}

// validatePointSceneRemark 前置校验积分操作场景码（≤64）与备注（≤255）长度，避免落库截断报 500。
func validatePointSceneRemark(scene, remark string) error {
	if len([]rune(strings.TrimSpace(scene))) > 64 {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "业务场景标识不能超过 64 个字符")
	}
	if len([]rune(strings.TrimSpace(remark))) > 255 {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "备注不能超过 255 个字符")
	}
	return nil
}

// briefFromRecord 将仓储受理记录映射为对外极简积分操作响应。
func briefFromRecord(rec repository.PointOpEnqueueRecord) model.PointOpBrief {
	return model.PointOpBrief{
		OpNo:             rec.OpNo,
		IdempotencyKey:   rec.IdempotencyKey,
		OpType:           sharedmodel.PointOpTypeName(rec.OpType),
		Points:           rec.Points,
		ActualPoints:     rec.ActualPoints,
		AvailableBalance: rec.AvailableBalance,
		FrozenBalance:    rec.FrozenBalance,
		Status:           rec.Status,
	}
}
