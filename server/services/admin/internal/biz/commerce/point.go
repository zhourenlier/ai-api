package commerce

import (
	"context"
	"log/slog"
	"strings"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	commercerepo "project.com/services/admin/internal/repository/commerce"
	"project.com/services/admin/model"
)

// PointUsecase 承载管理端产品活动积分规则设置、用户积分批次查看、手动发分/核减、操作单排查重推与按年流水检索业务逻辑。
type PointUsecase struct {
	points    commercerepo.PointRepository
	publisher EventPublisher
	cache     *redisx.Cache
	logger    *slog.Logger
}

// NewPointUsecase 创建管理端会员积分业务用例。
func NewPointUsecase(points commercerepo.PointRepository, publisher EventPublisher, cache *redisx.Cache, logger *slog.Logger) *PointUsecase {
	return &PointUsecase{points: points, publisher: publisher, cache: cache, logger: logger}
}

const adminPointsSettingCacheTTL = 5 * time.Minute

// GetSetting 获取当前产品的活动积分上限与有效天数配置（优先命中 Redis 缓存，异常自动回源 DB）。
func (u *PointUsecase) GetSetting(ctx context.Context, productID int) (model.AdminPointSetting, error) {
	loaded, _, err := redisx.GetOrLoad(ctx, u.cache, rediskeys.PointsSetting(productID), redisx.CacheOptions{
		TTL: adminPointsSettingCacheTTL,
	}, func(loadCtx context.Context) (sharedmodel.PointsSetting, bool, error) {
		setting, getErr := u.points.GetSetting(loadCtx, productID)
		if getErr != nil {
			return sharedmodel.PointsSetting{}, false, getErr
		}
		return sharedmodel.PointsSetting{
			ActivityMaxPoints:  setting.ActivityMaxPoints,
			ActivityExpireDays: setting.ActivityExpireDays,
		}, true, nil
	})
	if err != nil {
		return model.AdminPointSetting{}, err
	}
	norm := sharedmodel.NormalizePointsSetting(loaded)
	return model.AdminPointSetting{
		ActivityMaxPoints:  norm.ActivityMaxPoints,
		ActivityExpireDays: norm.ActivityExpireDays,
	}, nil
}

// UpdateSetting 校验并保存当前产品的活动积分上限与有效天数配置，同时失效相关 Redis 缓存。
func (u *PointUsecase) UpdateSetting(ctx context.Context, productID, adminID int, value model.AdminPointSetting) (model.AdminPointSetting, error) {
	if msg := sharedmodel.ValidatePointsSetting(sharedmodel.PointsSetting{
		ActivityMaxPoints:  value.ActivityMaxPoints,
		ActivityExpireDays: value.ActivityExpireDays,
	}); msg != "" {
		return model.AdminPointSetting{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", msg)
	}
	saved, err := u.points.SaveSetting(ctx, productID, value, adminID)
	if err != nil {
		return model.AdminPointSetting{}, err
	}
	_ = u.cache.DeleteDetached(ctx, 2*time.Second, rediskeys.PointsSetting(productID))
	return saved, nil
}

// GetUserPoints 查询指定用户在当前产品下的实时积分汇总与分页批次记录。
func (u *PointUsecase) GetUserPoints(ctx context.Context, productID, userID int, query model.AdminUserPointsQuery) (model.AdminUserPointsDetail, error) {
	if userID <= 0 {
		return model.AdminUserPointsDetail{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "用户 ID 必须为正整数")
	}
	return u.points.GetUserPoints(ctx, productID, userID, query, time.Now().UTC())
}

// GrantByAdmin 由管理员向指定用户发放永久、限时临时或活动积分，并主动失效该用户积分缓存。
func (u *PointUsecase) GrantByAdmin(ctx context.Context, productID int, input model.AdminPointGrantInput) (sharedmodel.PointAmount, model.AdminUserPointsDetail, error) {
	if input.UserID <= 0 {
		return 0, model.AdminUserPointsDetail{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "用户 ID 必须为正整数")
	}
	if input.Points.Centi() <= 0 {
		return 0, model.AdminUserPointsDetail{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "发放积分必须大于等于 0.01")
	}
	if input.BizType == 0 {
		input.BizType = sharedmodel.PointBizSystemGrant
	}
	if !sharedmodel.IsValidPointGrantBizType(input.BizType) {
		return 0, model.AdminUserPointsDetail{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "不支持的积分发放业务类型")
	}
	if input.BizType == sharedmodel.PointBizActivity {
		input.PointType = sharedmodel.PointTypeTemporary
	}
	if !sharedmodel.IsValidPointType(input.PointType) {
		return 0, model.AdminUserPointsDetail{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "积分类型仅支持 1(永久) 或 2(临时)")
	}
	if input.PointType == sharedmodel.PointTypeTemporary && input.BizType != sharedmodel.PointBizActivity && input.ExpireDays <= 0 {
		return 0, model.AdminUserPointsDetail{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "普通临时积分必须指定大于 0 的有效天数")
	}
	input.Remark = strings.TrimSpace(input.Remark)
	if len([]rune(input.Remark)) > 255 {
		return 0, model.AdminUserPointsDetail{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "备注不能超过 255 个字符")
	}
	actual, detail, err := u.points.GrantByAdmin(ctx, productID, input, time.Now().UTC())
	if err != nil {
		return 0, model.AdminUserPointsDetail{}, err
	}
	if delErr := u.cache.DeleteDetached(ctx, 2*time.Second, rediskeys.UserPointsSummary(productID, input.UserID)); delErr != nil && u.logger != nil {
		u.logger.Warn("invalidate user points summary cache failed", "product_id", productID, "user_id", input.UserID, "error", delErr)
	}
	return actual, detail, nil
}

// DeductByAdmin 由管理员手动核减/冲正指定用户积分（支持可选部分扣尽），并主动失效该用户积分缓存。
func (u *PointUsecase) DeductByAdmin(ctx context.Context, productID int, input model.AdminPointDeductInput) (string, sharedmodel.PointAmount, model.AdminUserPointsDetail, error) {
	if input.UserID <= 0 {
		return "", 0, model.AdminUserPointsDetail{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "用户 ID 必须为正整数")
	}
	if input.Points.Centi() <= 0 {
		return "", 0, model.AdminUserPointsDetail{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "核减积分必须大于等于 0.01")
	}
	input.Remark = strings.TrimSpace(input.Remark)
	if input.Remark == "" {
		return "", 0, model.AdminUserPointsDetail{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "手动核减积分必须填写原因备注")
	}
	if len([]rune(input.Remark)) > 255 {
		return "", 0, model.AdminUserPointsDetail{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "备注不能超过 255 个字符")
	}
	opNo, actual, detail, err := u.points.DeductByAdmin(ctx, productID, input, time.Now().UTC())
	if err != nil {
		return "", 0, model.AdminUserPointsDetail{}, err
	}
	if delErr := u.cache.DeleteDetached(ctx, 2*time.Second, rediskeys.UserPointsSummary(productID, input.UserID)); delErr != nil && u.logger != nil {
		u.logger.Warn("invalidate user points summary cache failed", "product_id", productID, "user_id", input.UserID, "error", delErr)
	}
	return opNo, actual, detail, nil
}

// ListLogs 分页检索当前产品子库按年独立表的积分变动流水。
func (u *PointUsecase) ListLogs(ctx context.Context, productID int, filter model.AdminPointLogFilter, page model.Page) ([]model.AdminPointLogItem, int, error) {
	return u.points.ListLogs(ctx, productID, filter, page.Normalize())
}

// ListOps 分页检索当前产品子库的积分操作单（支持排查 Pending 滞留、Failed 失败与 Frozen 冻结单）。
func (u *PointUsecase) ListOps(ctx context.Context, productID int, filter model.AdminPointOpFilter, page model.Page) ([]model.AdminPointOpItem, int, error) {
	return u.points.ListOps(ctx, productID, filter, page.Normalize())
}

// RequeueOp 手动重推滞留超过 5 秒仍处于处理中（Pending）的异步积分队列单，终态或冻结单明确拒绝。
func (u *PointUsecase) RequeueOp(ctx context.Context, productID int, productKey, queueMode string, opID int, requestID string) (model.AdminPointOpItem, error) {
	if opID <= 0 {
		return model.AdminPointOpItem{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "操作单 ID 必须为正整数")
	}
	op, err := u.points.GetOpByID(ctx, productID, opID)
	if err != nil {
		return model.AdminPointOpItem{}, err
	}
	isAsyncQueueOp := op.OpType == sharedmodel.PointOpTypeDeduct || op.OpType == sharedmodel.PointOpTypeRefund || op.OpType == sharedmodel.PointOpTypeGrant
	if op.Status != sharedmodel.PointOpStatusPending || !isAsyncQueueOp {
		return model.AdminPointOpItem{}, model.NewError(model.ErrorConflict, "POINT_OP_NOT_REQUEUEABLE", "仅处理中的异步队列积分操作单允许重推")
	}
	if time.Since(op.CreatedAt) < 5*time.Second {
		return model.AdminPointOpItem{}, model.NewError(model.ErrorConflict, "POINT_OP_NOT_REQUEUEABLE", "操作单刚进入队列，请 5 秒后若仍未落账再执行重推")
	}
	if u.publisher != nil {
		evt, evtErr := messaging.NewProductEvent(messaging.EventPointsOperationRequested, productID, requestID, messaging.PointsOperationPayload{
			OpID:           op.ID,
			OpNo:           op.OpNo,
			UserID:         op.UserID,
			OpType:         op.OpType,
			IdempotencyKey: op.IdempotencyKey,
		})
		if evtErr != nil {
			return model.AdminPointOpItem{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "构造积分重推事件失败", evtErr)
		}
		if pubErr := u.publisher.Publish(ctx, evt, queueMode, productKey); pubErr != nil && u.logger != nil {
			u.logger.Warn("admin requeue point op publish failed (outbox fallback active)", "op_no", op.OpNo, "error", pubErr)
		}
	}
	return op, nil
}
