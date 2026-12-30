package commerce

import (
	"context"
	"errors"
	"time"

	"project.com/conf"
	productdata "project.com/data/product"
	"project.com/data/product/ent"
	pointdata "project.com/data/product/point"
	sharedmodel "project.com/model"
	"project.com/services/admin/model"
)

// PointRepository 定义管理端积分设置、用户积分明细、手动发分/核减、操作单检索与年度流水查询的窄仓储接口。
type PointRepository interface {
	GetSetting(ctx context.Context, productID int) (model.AdminPointSetting, error)
	SaveSetting(ctx context.Context, productID int, setting model.AdminPointSetting, adminID int) (model.AdminPointSetting, error)
	GetUserPoints(ctx context.Context, productID, userID int, query model.AdminUserPointsQuery, now time.Time) (model.AdminUserPointsDetail, error)
	GrantByAdmin(ctx context.Context, productID int, input model.AdminPointGrantInput, now time.Time) (sharedmodel.PointAmount, model.AdminUserPointsDetail, error)
	DeductByAdmin(ctx context.Context, productID int, input model.AdminPointDeductInput, now time.Time) (string, sharedmodel.PointAmount, model.AdminUserPointsDetail, error)
	ListLogs(ctx context.Context, productID int, filter model.AdminPointLogFilter, page model.Page) ([]model.AdminPointLogItem, int, error)
	ListOps(ctx context.Context, productID int, filter model.AdminPointOpFilter, page model.Page) ([]model.AdminPointOpItem, int, error)
	GetOpByID(ctx context.Context, productID, opID int) (model.AdminPointOpItem, error)
}

type pointRepository struct {
	products *productdata.ProductDBManager
	location *time.Location
}

// NewPointRepository 创建管理端积分仓储实现，并对齐配置时区以保证按年分区裁剪一致。
func NewPointRepository(products *productdata.ProductDBManager, cfg *conf.Configs) PointRepository {
	var loc *time.Location
	if cfg != nil {
		loc = cfg.Analytics.Location()
	} else {
		loc = productdata.ResolvePartitionLocation("")
	}
	return &pointRepository{products: products, location: loc}
}

// GetSetting 读取目标产品子库的活动积分上限与有效天数配置。
func (r *pointRepository) GetSetting(ctx context.Context, productID int) (model.AdminPointSetting, error) {
	db, err := openAdminProductDB(ctx, r.products, productID)
	if err != nil {
		return model.AdminPointSetting{}, err
	}
	s, err := db.Settings().GetPoints(ctx)
	if err != nil {
		return model.AdminPointSetting{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "读取积分规则配置失败", err)
	}
	return model.AdminPointSetting{
		ActivityMaxPoints:  s.ActivityMaxPoints,
		ActivityExpireDays: s.ActivityExpireDays,
	}, nil
}

// SaveSetting 保存目标产品子库的活动积分上限与有效天数配置。
func (r *pointRepository) SaveSetting(ctx context.Context, productID int, value model.AdminPointSetting, adminID int) (model.AdminPointSetting, error) {
	db, err := openAdminProductDB(ctx, r.products, productID)
	if err != nil {
		return model.AdminPointSetting{}, err
	}
	saved, err := db.Settings().SavePoints(ctx, sharedmodel.PointsSetting{
		ActivityMaxPoints:  value.ActivityMaxPoints,
		ActivityExpireDays: value.ActivityExpireDays,
	}, &adminID)
	if err != nil {
		return model.AdminPointSetting{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "保存积分规则配置失败", err)
	}
	return model.AdminPointSetting{
		ActivityMaxPoints:  saved.ActivityMaxPoints,
		ActivityExpireDays: saved.ActivityExpireDays,
	}, nil
}

// GetUserPoints 查询指定用户在当前产品下的实时积分汇总与分页积分批次记录。
func (r *pointRepository) GetUserPoints(ctx context.Context, productID, userID int, query model.AdminUserPointsQuery, now time.Time) (model.AdminUserPointsDetail, error) {
	db, err := openAdminProductDB(ctx, r.products, productID)
	if err != nil {
		return model.AdminUserPointsDetail{}, err
	}
	if _, err := db.Users().GetByID(ctx, userID); err != nil {
		if ent.IsNotFound(err) {
			return model.AdminUserPointsDetail{}, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "产品用户不存在")
		}
		return model.AdminUserPointsDetail{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "查询产品用户失败", err)
	}
	return buildAdminUserPointsDetail(ctx, db, userID, query, now)
}

// GrantByAdmin 在产品子库单一事务内执行管理员手动积分发放（永久单行 / 活动封顶续期 / 普通临时批次）并返回最新明细。
func (r *pointRepository) GrantByAdmin(ctx context.Context, productID int, input model.AdminPointGrantInput, now time.Time) (sharedmodel.PointAmount, model.AdminUserPointsDetail, error) {
	db, err := openAdminProductDB(ctx, r.products, productID)
	if err != nil {
		return 0, model.AdminUserPointsDetail{}, err
	}
	var actualCenti int64
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		setting, setErr := tx.Settings().GetPoints(ctx)
		if setErr != nil {
			return setErr
		}
		var expireAt *time.Time
		if input.PointType == sharedmodel.PointTypeTemporary && input.BizType != sharedmodel.PointBizActivity && input.ExpireDays > 0 {
			t := now.AddDate(0, 0, input.ExpireDays)
			expireAt = &t
		}
		_, granted, grantErr := tx.GrantPointDirectTx(ctx, pointdata.DirectGrantInput{
			UserID:          input.UserID,
			PointType:       input.PointType,
			BizType:         input.BizType,
			PointsCenti:     input.Points.Centi(),
			ExpireAt:        expireAt,
			Scene:           "admin_grant",
			Remark:          input.Remark,
			OperatorType:    sharedmodel.PointOperatorAdmin,
			OperatorID:      input.OperatorAdminID,
			ActivitySetting: setting,
			Now:             now,
		})
		if grantErr != nil {
			return grantErr
		}
		actualCenti = granted
		return nil
	})
	if err != nil {
		if ent.IsNotFound(err) {
			return 0, model.AdminUserPointsDetail{}, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "产品用户不存在")
		}
		return 0, model.AdminUserPointsDetail{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "管理员发放积分失败", err)
	}
	detail, err := buildAdminUserPointsDetail(ctx, db, input.UserID, model.AdminUserPointsQuery{Page: 1, PageSize: 20}, now)
	if err != nil {
		return 0, model.AdminUserPointsDetail{}, err
	}
	return sharedmodel.PointAmountFromCenti(actualCenti), detail, nil
}

// DeductByAdmin 在产品子库单一事务内执行管理员手动核减/冲正积分并返回操作单号、实际核减额与最新明细。
func (r *pointRepository) DeductByAdmin(ctx context.Context, productID int, input model.AdminPointDeductInput, now time.Time) (string, sharedmodel.PointAmount, model.AdminUserPointsDetail, error) {
	db, err := openAdminProductDB(ctx, r.products, productID)
	if err != nil {
		return "", 0, model.AdminUserPointsDetail{}, err
	}
	var res pointdata.AdminDeductResult
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		var txErr error
		res, txErr = tx.AdminDeductPointDirectTx(ctx, pointdata.AdminDeductInput{
			UserID:          input.UserID,
			PointsCenti:     input.Points.Centi(),
			AllowPartial:    input.AllowPartial,
			Remark:          input.Remark,
			OperatorAdminID: input.OperatorAdminID,
			Now:             now,
		})
		return txErr
	})
	if err != nil {
		if ent.IsNotFound(err) {
			return "", 0, model.AdminUserPointsDetail{}, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "产品用户不存在")
		}
		if errors.Is(err, pointdata.ErrInsufficientPoints) {
			return "", 0, model.AdminUserPointsDetail{}, model.NewError(model.ErrorConflict, "INSUFFICIENT_POINTS", "用户当前可用积分不足以完成核减")
		}
		return "", 0, model.AdminUserPointsDetail{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "管理员核减积分失败", err)
	}
	detail, err := buildAdminUserPointsDetail(ctx, db, input.UserID, model.AdminUserPointsQuery{Page: 1, PageSize: 20}, now)
	if err != nil {
		return "", 0, model.AdminUserPointsDetail{}, err
	}
	opNo := ""
	if res.Op != nil {
		opNo = res.Op.OpNo
	}
	return opNo, sharedmodel.PointAmountFromCenti(res.ActualCenti), detail, nil
}

// ListLogs 按指定年份独立物理表 user_point_logs_<YYYY>（缺省取业务时区当年）、用户、业务类型与幂等键分页查询积分记录。
func (r *pointRepository) ListLogs(ctx context.Context, productID int, filter model.AdminPointLogFilter, page model.Page) ([]model.AdminPointLogItem, int, error) {
	db, err := openAdminProductDB(ctx, r.products, productID)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := db.UserPointLogs().WithLocation(r.location).List(ctx, pointdata.LogListFilter{
		Year:           filter.Year,
		UserID:         filter.UserID,
		BizType:        filter.BizType,
		Direction:      filter.Direction,
		IdempotencyKey: filter.IdempotencyKey,
		Page:           page.Page,
		PageSize:       page.PageSize,
	})
	if err != nil {
		return nil, 0, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "查询积分记录列表失败", err)
	}
	items := make([]model.AdminPointLogItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.AdminPointLogItem{
			Year:               row.Year,
			ID:                 row.ID,
			UserID:             row.UserID,
			OpID:               row.OpID,
			BucketID:           row.BucketID,
			PointType:          row.PointType,
			PointTypeLabel:     sharedmodel.PointTypeLabel(row.PointType),
			BizType:            row.BizType,
			BizTypeLabel:       sharedmodel.PointBizTypeLabel(row.BizType),
			Direction:          row.Direction,
			Points:             sharedmodel.PointAmountFromCenti(row.PointsCenti),
			BucketBalanceAfter: sharedmodel.PointAmountFromCenti(row.BucketBalanceAfterCenti),
			IdempotencyKey:     row.IdempotencyKey,
			Scene:              row.Scene,
			Remark:             row.Remark,
			OperatorType:       row.OperatorType,
			OperatorID:         row.OperatorID,
			CreatedAt:          row.CreatedAt,
		})
	}
	return items, total, nil
}

// ListOps 按用户、操作类型、业务类型、状态与幂等键分页查询产品子库积分操作凭证列表。
func (r *pointRepository) ListOps(ctx context.Context, productID int, filter model.AdminPointOpFilter, page model.Page) ([]model.AdminPointOpItem, int, error) {
	db, err := openAdminProductDB(ctx, r.products, productID)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := db.UserPointOps().List(ctx, pointdata.OpListFilter{
		UserID:            filter.UserID,
		OpType:            filter.OpType,
		BizType:           filter.BizType,
		Status:            filter.Status,
		IdempotencyKey:    filter.IdempotencyKey,
		RefIdempotencyKey: filter.RefIdempotencyKey,
		Page:              page.Page,
		PageSize:          page.PageSize,
	})
	if err != nil {
		return nil, 0, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "查询积分操作单列表失败", err)
	}
	items := make([]model.AdminPointOpItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, mapAdminPointOpItem(row))
	}
	return items, total, nil
}

// GetOpByID 按主键查询单笔积分操作凭证详情，供滞留单手工重推使用。
func (r *pointRepository) GetOpByID(ctx context.Context, productID, opID int) (model.AdminPointOpItem, error) {
	db, err := openAdminProductDB(ctx, r.products, productID)
	if err != nil {
		return model.AdminPointOpItem{}, err
	}
	row, err := db.UserPointOps().GetByID(ctx, opID)
	if err != nil {
		if ent.IsNotFound(err) {
			return model.AdminPointOpItem{}, model.NewError(model.ErrorNotFound, "POINT_OP_NOT_FOUND", "积分操作单不存在")
		}
		return model.AdminPointOpItem{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "查询积分操作单失败", err)
	}
	return mapAdminPointOpItem(row), nil
}

// mapAdminPointOpItem 将底层 Ent 积分操作凭证映射为管理端展示视图。
func mapAdminPointOpItem(row *ent.UserPointOp) model.AdminPointOpItem {
	allocs := make([]model.AdminPointOpAllocation, 0, len(row.Allocations))
	for _, a := range row.Allocations {
		allocs = append(allocs, model.AdminPointOpAllocation{
			BucketID:       a.BucketID,
			PointType:      a.PointType,
			PointTypeLabel: sharedmodel.PointTypeLabel(a.PointType),
			BizType:        a.BizType,
			BizTypeLabel:   sharedmodel.PointBizTypeLabel(a.BizType),
			Points:         sharedmodel.PointAmountFromCenti(a.PointsCenti),
		})
	}
	return model.AdminPointOpItem{
		ID:                row.ID,
		OpNo:              row.OpNo,
		UserID:            row.UserID,
		OpType:            row.OpType,
		OpTypeName:        sharedmodel.PointOpTypeName(row.OpType),
		BizType:           row.BizType,
		BizTypeLabel:      sharedmodel.PointBizTypeLabel(row.BizType),
		IdempotencyKey:    row.IdempotencyKey,
		RefIdempotencyKey: row.RefIdempotencyKey,
		Points:            sharedmodel.PointAmountFromCenti(row.PointsCenti),
		ActualPoints:      sharedmodel.PointAmountFromCenti(row.ActualCenti),
		RefundedPoints:    sharedmodel.PointAmountFromCenti(row.RefundedCenti),
		Status:            row.Status,
		StatusLabel:       sharedmodel.PointOpStatusLabel(row.Status),
		Allocations:       allocs,
		Scene:             row.Scene,
		Remark:            row.Remark,
		OperatorType:      row.OperatorType,
		OperatorID:        row.OperatorID,
		CreatedAt:         row.CreatedAt,
		CompletedAt:       row.CompletedAt,
	}
}

// buildAdminUserPointsDetail 汇总单个用户的实时积分余额与分页批次明细视图。
func buildAdminUserPointsDetail(ctx context.Context, db *productdata.ProductData, userID int, query model.AdminUserPointsQuery, now time.Time) (model.AdminUserPointsDetail, error) {
	page := query.Page
	if page <= 0 {
		page = 1
	}
	pageSize := query.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	sum, err := db.UserPoints().GetSummary(ctx, userID, now)
	if err != nil {
		return model.AdminUserPointsDetail{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "查询用户积分汇总失败", err)
	}
	rows, total, err := db.UserPoints().ListBucketsPaged(ctx, userID, query.IncludeInactive, page, pageSize)
	if err != nil {
		return model.AdminUserPointsDetail{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "查询用户积分批次失败", err)
	}
	buckets := make([]model.AdminUserPointBucket, 0, len(rows))
	for _, b := range rows {
		buckets = append(buckets, model.AdminUserPointBucket{
			ID:             b.ID,
			UserID:         b.UserID,
			PointType:      b.PointType,
			PointTypeLabel: sharedmodel.PointTypeLabel(b.PointType),
			BizType:        b.BizType,
			BizTypeLabel:   sharedmodel.PointBizTypeLabel(b.BizType),
			TotalPoints:    sharedmodel.PointAmountFromCenti(b.TotalCenti),
			Balance:        sharedmodel.PointAmountFromCenti(b.BalanceCenti),
			Frozen:         sharedmodel.PointAmountFromCenti(b.FrozenCenti),
			ExpireAt:       b.ExpireAt,
			Status:         b.Status,
			SourceRef:      b.SourceRef,
			Remark:         b.Remark,
			CreatedAt:      b.CreatedAt,
			UpdatedAt:      b.UpdatedAt,
		})
	}
	return model.AdminUserPointsDetail{
		UserID:             userID,
		AvailableBalance:   sharedmodel.PointAmountFromCenti(sum.AvailableCenti),
		PermanentBalance:   sharedmodel.PointAmountFromCenti(sum.PermanentCenti),
		TemporaryBalance:   sharedmodel.PointAmountFromCenti(sum.TemporaryCenti),
		ActivityBalance:    sharedmodel.PointAmountFromCenti(sum.ActivityCenti),
		FrozenBalance:      sharedmodel.PointAmountFromCenti(sum.FrozenCenti),
		PendingDeduct:      sharedmodel.PointAmountFromCenti(sum.PendingDeductCenti),
		NearestExpireAt:    sum.NearestExpireAt,
		NearestExpirePoint: sharedmodel.PointAmountFromCenti(sum.NearestExpireCenti),
		BucketTotal:        total,
		BucketPage:         page,
		BucketPageSize:     pageSize,
		Buckets:            buckets,
	}, nil
}
