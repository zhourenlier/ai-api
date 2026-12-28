package repository

import (
	"context"
	"errors"
	"log/slog"
	"time"

	productdata "project.com/data/product"
	productent "project.com/data/product/ent"
	sharedmodel "project.com/model"
	"project.com/services/admin/model"
)

// PlanRepository 定义管理端按整数产品 ID 访问对应产品子库 plans 表的仓储接口。
type PlanRepository interface {
	ListByType(ctx context.Context, productID, planType int, filter model.PlanListFilter, page model.Page) ([]model.Plan, int, error)
	GetByIDAndType(ctx context.Context, productID, planID, planType int) (model.Plan, error)
	Create(ctx context.Context, productID int, input model.PlanPersistCreateInput) (model.Plan, error)
	Update(ctx context.Context, productID, planID, planType int, input model.PlanPersistUpdateInput) (model.Plan, error)
	SoftDelete(ctx context.Context, productID, planID, planType int, deletedAt time.Time) (int, error)
}

type planRepository struct {
	manager *productdata.ProductDBManager
}

// NewPlanRepository 创建经 ProductDBManager 路由的多产品套餐仓储实现。
func NewPlanRepository(manager *productdata.ProductDBManager) PlanRepository {
	return &planRepository{manager: manager}
}

// ListByType 按套餐类型与筛选条件分页查询指定产品子库中的未软删套餐列表。
func (r *planRepository) ListByType(ctx context.Context, productID, planType int, filter model.PlanListFilter, page model.Page) ([]model.Plan, int, error) {
	db, err := openPlanProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := db.Plans().ListByType(ctx, productdata.PlanListFilter{
		PlanType:     planType,
		Keyword:      filter.Keyword,
		Status:       filter.Status,
		WechatMchID:  filter.WechatMchID,
		AlipayMchID:  filter.AlipayMchID,
		IOSProductID: filter.IOSProductID,
		Offset:       page.Offset(),
		Limit:        page.PageSize,
	})
	if err != nil {
		return nil, 0, mapPlanError(err)
	}
	items := make([]model.Plan, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAdminPlanModel(row))
	}
	return items, total, nil
}

// GetByIDAndType 按主键与套餐类型查询单条未软删套餐并转换为领域对象。
func (r *planRepository) GetByIDAndType(ctx context.Context, productID, planID, planType int) (model.Plan, error) {
	db, err := openPlanProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.Plan{}, err
	}
	row, err := db.Plans().GetByIDAndType(ctx, planID, planType)
	if err != nil {
		return model.Plan{}, mapPlanError(err)
	}
	return toAdminPlanModel(row), nil
}

// Create 在指定产品子库中新增套餐并转换唯一索引冲突为稳定领域错误码。
func (r *planRepository) Create(ctx context.Context, productID int, input model.PlanPersistCreateInput) (model.Plan, error) {
	db, err := openPlanProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.Plan{}, err
	}
	created, err := db.Plans().Create(ctx, productdata.PlanCreateInput{
		PlanType:           input.PlanType,
		Code:               input.Code,
		Name:               input.Name,
		Subtitle:           input.Subtitle,
		Badge:              input.Badge,
		Currency:           input.Currency,
		PriceCents:         input.PriceCents,
		OriginalPriceCents: input.OriginalPriceCents,
		AllowCustomPrice:   input.AllowCustomPrice,
		Status:             input.Status,
		SortOrder:          input.SortOrder,
		PaymentConfig:      input.PaymentConfig,
		PlanInfo:           input.PlanInfo,
		Params:             input.Params,
		Remark:             input.Remark,
	})
	if err != nil {
		return model.Plan{}, mapPlanError(err)
	}
	return toAdminPlanModel(created), nil
}

// Update 按主键与套餐类型更新未软删套餐记录并返回最新领域对象。
func (r *planRepository) Update(ctx context.Context, productID, planID, planType int, input model.PlanPersistUpdateInput) (model.Plan, error) {
	db, err := openPlanProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.Plan{}, err
	}
	updated, err := db.Plans().Update(ctx, planID, planType, productdata.PlanUpdateInput{
		Code:               input.Code,
		Name:               input.Name,
		Subtitle:           input.Subtitle,
		Badge:              input.Badge,
		Currency:           input.Currency,
		PriceCents:         input.PriceCents,
		OriginalPriceCents: input.OriginalPriceCents,
		AllowCustomPrice:   input.AllowCustomPrice,
		Status:             input.Status,
		SortOrder:          input.SortOrder,
		PaymentConfig:      input.PaymentConfig,
		PlanInfo:           input.PlanInfo,
		Params:             input.Params,
		Remark:             input.Remark,
	})
	if err != nil {
		return model.Plan{}, mapPlanError(err)
	}
	return toAdminPlanModel(updated), nil
}

// SoftDelete 按主键与套餐类型执行软删除，返回实际更新行数供用例判断是否存在。
func (r *planRepository) SoftDelete(ctx context.Context, productID, planID, planType int, deletedAt time.Time) (int, error) {
	db, err := openPlanProductDB(ctx, r.manager, productID)
	if err != nil {
		return 0, err
	}
	affected, err := db.Plans().SoftDelete(ctx, planID, planType, deletedAt)
	if err != nil {
		return 0, mapPlanError(err)
	}
	return affected, nil
}

// openPlanProductDB 经 ProductDBManager 获取复用产品子库连接池并映射为管理端稳定领域错误。
func openPlanProductDB(ctx context.Context, manager *productdata.ProductDBManager, productID int) (*productdata.ProductData, error) {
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

// toAdminPlanModel 将产品子库 Ent 套餐实体映射为纯领域对象，绝不向 biz 泄漏 *ent.Plan。
func toAdminPlanModel(row *productent.Plan) model.Plan {
	params := row.Params
	if params == nil {
		params = map[string]any{}
	}
	out := model.Plan{
		ID:                 row.ID,
		PlanType:           row.PlanType,
		Code:               row.Code,
		Name:               row.Name,
		Subtitle:           row.Subtitle,
		Badge:              row.Badge,
		Currency:           row.Currency,
		PriceCents:         row.PriceCents,
		OriginalPriceCents: row.OriginalPriceCents,
		AllowCustomPrice:   row.AllowCustomPrice,
		Status:             row.Status,
		SortOrder:          row.SortOrder,
		PaymentConfig:      row.PaymentConfig,
		Params:             params,
		Remark:             row.Remark,
		CreatedAt:          row.CreatedAt,
		UpdatedAt:          row.UpdatedAt,
	}
	switch row.PlanType {
	case sharedmodel.PlanTypeMembership:
		info, err := sharedmodel.DecodeMembershipPlanInfo(row.PlanInfo)
		if err != nil {
			slog.Warn("decode admin membership plan_info failed", "plan_id", row.ID, "error", err)
		} else {
			out.MembershipInfo = &info
		}
	case sharedmodel.PlanTypePoints:
		info, err := sharedmodel.DecodePointsPlanInfo(row.PlanInfo)
		if err != nil {
			slog.Warn("decode admin points plan_info failed", "plan_id", row.ID, "error", err)
		} else {
			out.PointsInfo = &info
		}
	}
	return out
}

// mapPlanError 将产品子库套餐查询与写入异常映射为精确的 HTTP 领域错误码。
func mapPlanError(err error) error {
	if err == nil {
		return nil
	}
	if productent.IsNotFound(err) {
		return model.NewError(model.ErrorNotFound, "PLAN_NOT_FOUND", "套餐不存在或已删除")
	}
	switch productdata.UniqueConflictField(err) {
	case "plan_code":
		return model.NewError(model.ErrorConflict, "PLAN_CODE_EXISTS", "当前产品下已存在相同套餐编码")
	case "ios_product_id":
		return model.NewError(model.ErrorConflict, "PLAN_IOS_PRODUCT_EXISTS", "当前产品下该 iOS 商品 ID 已被其他套餐绑定")
	default:
		return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
}
