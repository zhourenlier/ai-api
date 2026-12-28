package commerce

import (
	"context"
	"errors"
	"time"

	productdata "project.com/data/product"
	coupondata "project.com/data/product/coupon"
	productent "project.com/data/product/ent"
	sharedmodel "project.com/model"
	"project.com/services/admin/model"
)

// CouponRepository 定义管理端按整数产品 ID 管理优惠券模板、定向派发、单张作废与使用记录查询的仓储接口。
type CouponRepository interface {
	List(ctx context.Context, productID int, filter model.CouponListFilter, page model.Page) ([]model.Coupon, int, error)
	GetByID(ctx context.Context, productID, couponID int) (model.Coupon, error)
	Create(ctx context.Context, productID int, input model.CouponUpsertInput) (model.Coupon, error)
	Update(ctx context.Context, productID, couponID int, input model.CouponUpsertInput) (model.Coupon, error)
	SoftDelete(ctx context.Context, productID, couponID int, deletedAt time.Time) (int, error)
	GrantToUser(ctx context.Context, productID, couponID, userID int, now time.Time) (model.UserCoupon, error)
	ListUserCoupons(ctx context.Context, productID int, filter model.UserCouponListFilter, page model.Page) ([]model.UserCoupon, int, error)
	RevokeUserCoupon(ctx context.Context, productID, userCouponID int, now time.Time) (int, error)
	ListUsages(ctx context.Context, productID int, filter model.CouponUsageListFilter, page model.Page) ([]model.CouponUsage, int, error)
}

type couponRepository struct {
	manager *productdata.ProductDBManager
}

// NewCouponRepository 创建经 ProductDBManager 路由的多产品优惠券仓储实现。
func NewCouponRepository(manager *productdata.ProductDBManager) CouponRepository {
	return &couponRepository{manager: manager}
}

// List 按关键词、状态与公开属性分页查询指定产品子库中的未软删优惠券模板。
func (r *couponRepository) List(ctx context.Context, productID int, filter model.CouponListFilter, page model.Page) ([]model.Coupon, int, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := db.Coupons().List(ctx, coupondata.ListFilter{
		Keyword:  filter.Keyword,
		Status:   filter.Status,
		IsPublic: filter.IsPublic,
		Offset:   page.Offset(),
		Limit:    page.PageSize,
	})
	if err != nil {
		return nil, 0, mapCouponError(err)
	}
	items := make([]model.Coupon, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAdminCouponModel(row))
	}
	return items, total, nil
}

// GetByID 按主键 ID 查询单条未软删优惠券模板。
func (r *couponRepository) GetByID(ctx context.Context, productID, couponID int) (model.Coupon, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.Coupon{}, err
	}
	row, err := db.Coupons().GetByID(ctx, couponID)
	if err != nil {
		return model.Coupon{}, mapCouponError(err)
	}
	return toAdminCouponModel(row), nil
}

// Create 在指定产品子库中新增优惠券模板并转换编码唯一冲突为稳定领域错误码。
func (r *couponRepository) Create(ctx context.Context, productID int, input model.CouponUpsertInput) (model.Coupon, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.Coupon{}, err
	}
	created, err := db.Coupons().Create(ctx, toCouponDataInput(input))
	if err != nil {
		return model.Coupon{}, mapCouponError(err)
	}
	return toAdminCouponModel(created), nil
}

// Update 更新指定产品子库中未软删优惠券模板。
func (r *couponRepository) Update(ctx context.Context, productID, couponID int, input model.CouponUpsertInput) (model.Coupon, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.Coupon{}, err
	}
	updated, err := db.Coupons().Update(ctx, couponID, toCouponDataInput(input))
	if err != nil {
		return model.Coupon{}, mapCouponError(err)
	}
	return toAdminCouponModel(updated), nil
}

// SoftDelete 对指定优惠券模板执行软删除，返回受影响行数。
func (r *couponRepository) SoftDelete(ctx context.Context, productID, couponID int, deletedAt time.Time) (int, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return 0, err
	}
	affected, err := db.Coupons().SoftDelete(ctx, couponID, deletedAt)
	if err != nil {
		return 0, mapCouponError(err)
	}
	return affected, nil
}

// GrantToUser 在产品子库单一事务内向指定用户定向派发一张优惠券并原子递增库存与领取人数统计。
func (r *couponRepository) GrantToUser(ctx context.Context, productID, couponID, userID int, now time.Time) (model.UserCoupon, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.UserCoupon{}, err
	}
	if _, err := db.Users().GetByID(ctx, userID); err != nil {
		if productent.IsNotFound(err) {
			return model.UserCoupon{}, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "目标用户不存在")
		}
		return model.UserCoupon{}, mapCouponError(err)
	}
	var out model.UserCoupon
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		tpl, getErr := tx.Coupons().GetByID(ctx, couponID)
		if getErr != nil {
			return mapCouponError(getErr)
		}
		expireAt, expErr := sharedmodel.ResolveUserCouponExpireAt(now, tpl.ExpireType, tpl.ExpireDays, tpl.ExpireAt)
		if expErr != nil {
			return model.NewError(model.ErrorInvalid, "COUPON_EXPIRE_INVALID", "优惠券有效期配置无效")
		}
		if !expireAt.After(now) {
			return model.NewError(model.ErrorConflict, "COUPON_EXPIRED", "该优惠券固定截止日期已过期，无法派发")
		}
		existingCount, cntErr := tx.UserCoupons().CountByCouponAndUser(ctx, couponID, userID)
		if cntErr != nil {
			return mapCouponError(cntErr)
		}
		if incErr := tx.Coupons().IncrementClaimed(ctx, couponID, existingCount == 0); incErr != nil {
			return mapCouponError(incErr)
		}
		created, createErr := tx.UserCoupons().Create(ctx, couponID, userID, expireAt, now)
		if createErr != nil {
			return mapCouponError(createErr)
		}
		out = model.UserCoupon{
			ID:         created.ID,
			CouponID:   created.CouponID,
			CouponCode: tpl.Code,
			CouponName: tpl.Name,
			UserID:     created.UserID,
			Status:     created.Status,
			OrderNo:    created.OrderNo,
			ExpireAt:   created.ExpireAt,
			ClaimedAt:  created.ClaimedAt,
			UsedAt:     created.UsedAt,
		}
		return nil
	})
	return out, err
}

// ListUserCoupons 分页查询指定产品下的用户领券明细并批量回填券模板名称（杜绝 N+1 查询）。
func (r *couponRepository) ListUserCoupons(ctx context.Context, productID int, filter model.UserCouponListFilter, page model.Page) ([]model.UserCoupon, int, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := db.UserCoupons().List(ctx, coupondata.UserCouponListFilter{
		UserID:   filter.UserID,
		CouponID: filter.CouponID,
		Status:   filter.Status,
		Offset:   page.Offset(),
		Limit:    page.PageSize,
	})
	if err != nil {
		return nil, 0, mapCouponError(err)
	}
	couponMap, err := loadCouponMapByIDs(ctx, db, collectCouponIDsFromUserCoupons(rows))
	if err != nil {
		return nil, 0, mapCouponError(err)
	}
	items := make([]model.UserCoupon, 0, len(rows))
	for _, row := range rows {
		tpl := couponMap[row.CouponID]
		item := model.UserCoupon{
			ID:        row.ID,
			CouponID:  row.CouponID,
			UserID:    row.UserID,
			Status:    row.Status,
			OrderNo:   row.OrderNo,
			ExpireAt:  row.ExpireAt,
			ClaimedAt: row.ClaimedAt,
			UsedAt:    row.UsedAt,
		}
		if tpl != nil {
			item.CouponCode = tpl.Code
			item.CouponName = tpl.Name
		}
		items = append(items, item)
	}
	return items, total, nil
}

// RevokeUserCoupon 紧急作废单张未使用的用户优惠券，返回受影响行数。
func (r *couponRepository) RevokeUserCoupon(ctx context.Context, productID, userCouponID int, now time.Time) (int, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return 0, err
	}
	affected, err := db.UserCoupons().RevokeSingle(ctx, userCouponID, now)
	if err != nil {
		return 0, mapCouponError(err)
	}
	return affected, nil
}

// ListUsages 分页查询指定产品下的优惠券核销与退回记录并批量回填券模板名称。
func (r *couponRepository) ListUsages(ctx context.Context, productID int, filter model.CouponUsageListFilter, page model.Page) ([]model.CouponUsage, int, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := db.CouponUsages().List(ctx, coupondata.UsageListFilter{
		CouponID: filter.CouponID,
		UserID:   filter.UserID,
		OrderNo:  filter.OrderNo,
		Status:   filter.Status,
		Offset:   page.Offset(),
		Limit:    page.PageSize,
	})
	if err != nil {
		return nil, 0, mapCouponError(err)
	}
	couponMap, err := loadCouponMapByIDs(ctx, db, collectCouponIDsFromUsages(rows))
	if err != nil {
		return nil, 0, mapCouponError(err)
	}
	items := make([]model.CouponUsage, 0, len(rows))
	for _, row := range rows {
		tpl := couponMap[row.CouponID]
		item := model.CouponUsage{
			ID:            row.ID,
			CouponID:      row.CouponID,
			UserCouponID:  row.UserCouponID,
			UserID:        row.UserID,
			OrderNo:       row.OrderNo,
			DiscountCents: row.DiscountCents,
			Status:        row.Status,
			UsedAt:        row.UsedAt,
			RefundedAt:    row.RefundedAt,
		}
		if tpl != nil {
			item.CouponCode = tpl.Code
			item.CouponName = tpl.Name
		}
		items = append(items, item)
	}
	return items, total, nil
}

// openAdminProductDB 统一经 ProductDBManager 获取产品子库连接池并转换连接状态错误为管理端领域错误。
func openAdminProductDB(ctx context.Context, manager *productdata.ProductDBManager, productID int) (*productdata.ProductData, error) {
	db, err := manager.Get(ctx, productID)
	if err == nil {
		return db, nil
	}
	switch {
	case errors.Is(err, productdata.ErrProductNotFound):
		return nil, model.NewError(model.ErrorNotFound, "PRODUCT_NOT_FOUND", "指定产品不存在")
	case errors.Is(err, productdata.ErrProductNotReady):
		return nil, model.NewError(model.ErrorForbidden, "PRODUCT_UNAVAILABLE", "指定产品尚未就绪或已停用")
	case errors.Is(err, productdata.ErrProductDBUnavailable):
		return nil, model.WrapError(model.ErrorUnavailable, "PRODUCT_DB_UNAVAILABLE", "目标产品数据库暂不可用", err)
	default:
		return nil, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
}

// loadCouponMapByIDs 批量按主键 ID 集合加载优惠券模板映射表，消除列表组装时的 N+1 查询。
func loadCouponMapByIDs(ctx context.Context, db *productdata.ProductData, ids []int) (map[int]*productent.Coupon, error) {
	rows, err := db.Coupons().GetByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int]*productent.Coupon, len(rows))
	for _, row := range rows {
		out[row.ID] = row
	}
	return out, nil
}

// collectCouponIDsFromUserCoupons 提取用户持券列表中的去重优惠券模板 ID 切片。
func collectCouponIDsFromUserCoupons(rows []*productent.UserCoupon) []int {
	seen := make(map[int]struct{}, len(rows))
	ids := make([]int, 0, len(rows))
	for _, row := range rows {
		if _, ok := seen[row.CouponID]; !ok {
			seen[row.CouponID] = struct{}{}
			ids = append(ids, row.CouponID)
		}
	}
	return ids
}

// collectCouponIDsFromUsages 提取优惠券使用记录列表中的去重优惠券模板 ID 切片。
func collectCouponIDsFromUsages(rows []*productent.CouponUsage) []int {
	seen := make(map[int]struct{}, len(rows))
	ids := make([]int, 0, len(rows))
	for _, row := range rows {
		if _, ok := seen[row.CouponID]; !ok {
			seen[row.CouponID] = struct{}{}
			ids = append(ids, row.CouponID)
		}
	}
	return ids
}

// toCouponDataInput 将管理端领域入参转换为 data/product/coupon 持久化入参。
func toCouponDataInput(input model.CouponUpsertInput) coupondata.UpsertInput {
	return coupondata.UpsertInput{
		Code:           input.Code,
		Name:           input.Name,
		IsPublic:       input.IsPublic,
		ScopeType:      input.ScopeType,
		PlanTypes:      input.PlanTypes,
		PlanIDs:        input.PlanIDs,
		DiscountType:   input.DiscountType,
		DiscountValue:  input.DiscountValue,
		MinAmountCents: input.MinAmountCents,
		ClaimStartAt:   input.ClaimStartAt,
		ClaimEndAt:     input.ClaimEndAt,
		ExpireType:     input.ExpireType,
		ExpireDays:     input.ExpireDays,
		ExpireAt:       input.ExpireAt,
		TotalCount:     input.TotalCount,
		PerUserLimit:   input.PerUserLimit,
		Status:         input.Status,
		Remark:         input.Remark,
	}
}

// toAdminCouponModel 将产品子库 Ent 优惠券实体映射为纯领域对象，绝不向 biz 泄漏 *ent.Coupon。
func toAdminCouponModel(row *productent.Coupon) model.Coupon {
	planTypes := row.PlanTypes
	if planTypes == nil {
		planTypes = []int{}
	}
	planIDs := row.PlanIds
	if planIDs == nil {
		planIDs = []int{}
	}
	return model.Coupon{
		ID:               row.ID,
		Code:             row.Code,
		Name:             row.Name,
		IsPublic:         row.IsPublic,
		ScopeType:        row.ScopeType,
		PlanTypes:        planTypes,
		PlanIDs:          planIDs,
		DiscountType:     row.DiscountType,
		DiscountValue:    row.DiscountValue,
		MinAmountCents:   row.MinAmountCents,
		ClaimStartAt:     row.ClaimStartAt,
		ClaimEndAt:       row.ClaimEndAt,
		ExpireType:       row.ExpireType,
		ExpireDays:       row.ExpireDays,
		ExpireAt:         row.ExpireAt,
		TotalCount:       row.TotalCount,
		PerUserLimit:     row.PerUserLimit,
		ClaimedCount:     row.ClaimedCount,
		ClaimedUserCount: row.ClaimedUserCount,
		UsedCount:        row.UsedCount,
		UsedUserCount:    row.UsedUserCount,
		Status:           row.Status,
		Remark:           row.Remark,
		CreatedAt:        row.CreatedAt,
		UpdatedAt:        row.UpdatedAt,
	}
}

// mapCouponError 将产品子库优惠券操作异常映射为稳定的管理端领域错误码。
func mapCouponError(err error) error {
	if err == nil {
		return nil
	}
	var domainErr *model.Error
	if errors.As(err, &domainErr) {
		return err
	}
	if errors.Is(err, coupondata.ErrCouponQuotaExhausted) {
		return model.NewError(model.ErrorConflict, "COUPON_QUOTA_EXHAUSTED", "优惠券已领完，无法继续发放")
	}
	if productent.IsNotFound(err) {
		return model.NewError(model.ErrorNotFound, "COUPON_NOT_FOUND", "优惠券不存在或已删除")
	}
	if productent.IsConstraintError(err) {
		return model.NewError(model.ErrorConflict, "COUPON_CODE_EXISTS", "当前产品下已存在相同优惠券编码")
	}
	return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
}
