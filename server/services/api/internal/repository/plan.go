package repository

import (
	"context"
	"errors"
	"log/slog"

	productdata "project.com/data/product"
	productent "project.com/data/product/ent"
	sharedmodel "project.com/model"
	"project.com/services/api/model"
)

// PlanRepository 定义用户端按整数产品 ID 只读查询启用态套餐列表与唯一套餐详情的仓储接口。
type PlanRepository interface {
	ListActiveByType(ctx context.Context, productID, planType int) ([]model.ClientPlan, error)
	GetActiveByID(ctx context.Context, productID, planID int) (model.ClientPlan, error)
}

type planRepository struct {
	manager *productdata.ProductDBManager
}

// NewPlanRepository 创建经 ProductDBManager 路由的用户端只读套餐仓储。
func NewPlanRepository(manager *productdata.ProductDBManager) PlanRepository {
	return &planRepository{manager: manager}
}

// ListActiveByType 查询指定产品子库下启用态且未软删除的某类型套餐列表并执行 C 端脱敏转换。
func (r *planRepository) ListActiveByType(ctx context.Context, productID, planType int) ([]model.ClientPlan, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return nil, err
	}
	rows, err := db.Plans().ListActiveByType(ctx, planType)
	if err != nil {
		return nil, mapClientPlanError(err)
	}
	items := make([]model.ClientPlan, 0, len(rows))
	for _, row := range rows {
		items = append(items, toClientPlanModel(row))
	}
	return items, nil
}

// GetActiveByID 按主键查询指定产品子库下的唯一启用态未软删除套餐，禁用或已软删除返回 PLAN_NOT_FOUND。
func (r *planRepository) GetActiveByID(ctx context.Context, productID, planID int) (model.ClientPlan, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.ClientPlan{}, err
	}
	row, err := db.Plans().GetActiveByID(ctx, planID)
	if err != nil {
		return model.ClientPlan{}, mapClientPlanError(err)
	}
	return toClientPlanModel(row), nil
}

// openProductDB 经 ProductDBManager 获取复用产品子库连接池并映射稳定领域错误。
func (r *planRepository) openProductDB(ctx context.Context, productID int) (*productdata.ProductData, error) {
	db, err := r.manager.Get(ctx, productID)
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

// toClientPlanModel 将产品子库 Ent 套餐记录转换为 C 端脱敏对象（严格剥离后端收单商户号与后台备注）。
func toClientPlanModel(row *productent.Plan) model.ClientPlan {
	params := row.Params
	if params == nil {
		params = map[string]any{}
	}
	out := model.ClientPlan{
		ID:                 row.ID,
		PlanType:           row.PlanType,
		Code:               row.Code,
		Name:               row.Name,
		Subtitle:           row.Subtitle,
		Badge:              row.Badge,
		Currency:           row.Currency,
		PriceCents:         row.PriceCents,
		OriginalPriceCents: row.OriginalPriceCents,
		SortOrder:          row.SortOrder,
		PaymentConfig: model.ClientPlanPaymentConfig{
			IOSProductID:     row.PaymentConfig.IOSProductID,
			AndroidProductID: row.PaymentConfig.AndroidProductID,
			AutoRenew:        row.PaymentConfig.AutoRenew,
		},
		Params: params,
	}
	switch row.PlanType {
	case sharedmodel.PlanTypeMembership:
		info, err := sharedmodel.DecodeMembershipPlanInfo(row.PlanInfo)
		if err != nil {
			slog.Warn("decode client membership plan_info failed", "plan_id", row.ID, "error", err)
		} else {
			out.MembershipInfo = &info
		}
	case sharedmodel.PlanTypePoints:
		info, err := sharedmodel.DecodePointsPlanInfo(row.PlanInfo)
		if err != nil {
			slog.Warn("decode client points plan_info failed", "plan_id", row.ID, "error", err)
		} else {
			out.PointsInfo = &info
		}
	}
	return out
}

// mapClientPlanError 将产品子库套餐只读查询错误映射为标准 C 端领域错误码。
func mapClientPlanError(err error) error {
	if err == nil {
		return nil
	}
	if productent.IsNotFound(err) {
		return model.NewError(model.ErrorNotFound, "PLAN_NOT_FOUND", "套餐不存在或已下架")
	}
	return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
}
