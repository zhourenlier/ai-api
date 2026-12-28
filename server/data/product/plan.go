package product

import (
	"context"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/plan"
	"project.com/data/product/ent/predicate"
	sharedmodel "project.com/model"
)

// PlanListFilter 描述后台按类型分页查询未软删套餐时的过滤条件（支持 JSONB 支付扩展二级索引过滤）。
type PlanListFilter struct {
	PlanType     int
	Keyword      string
	Status       *int
	WechatMchID  string
	AlipayMchID  string
	IOSProductID string
	Offset       int
	Limit        int
}

// PlanCreateInput 描述在当前产品子库中新增套餐所需的完整持久化字段。
type PlanCreateInput struct {
	PlanType           int
	Code               string
	Name               string
	Subtitle           string
	Badge              string
	Currency           string
	PriceCents         int64
	OriginalPriceCents int64
	AllowCustomPrice   bool
	Status             int
	SortOrder          int
	PaymentConfig      sharedmodel.PlanPaymentConfig
	PlanInfo           map[string]any
	Params             map[string]any
	Remark             string
}

// PlanUpdateInput 描述更新已有未软删套餐所需的完整持久化字段。
type PlanUpdateInput struct {
	Code               string
	Name               string
	Subtitle           string
	Badge              string
	Currency           string
	PriceCents         int64
	OriginalPriceCents int64
	AllowCustomPrice   bool
	Status             int
	SortOrder          int
	PaymentConfig      sharedmodel.PlanPaymentConfig
	PlanInfo           map[string]any
	Params             map[string]any
	Remark             string
}

// PlanProvider 封装单个产品子库 plans 表的 CRUD、软删除、支付扩展二级索引查询与 C 端上架查询能力。
type PlanProvider struct {
	client *ent.Client
}

// ListByType 按套餐类型与多维过滤条件分页查询当前产品子库中未软删的套餐，按 sort_order ASC, id ASC 排序。
func (p *PlanProvider) ListByType(ctx context.Context, filter PlanListFilter) ([]*ent.Plan, int, error) {
	query := p.client.Plan.Query().Where(
		plan.PlanTypeEQ(filter.PlanType),
		plan.DeletedAtIsNil(),
	)
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		query = query.Where(plan.Or(
			plan.NameContainsFold(kw),
			plan.CodeContainsFold(kw),
			plan.SubtitleContainsFold(kw),
		))
	}
	if filter.Status != nil {
		query = query.Where(plan.StatusEQ(*filter.Status))
	}
	if v := strings.TrimSpace(filter.WechatMchID); v != "" {
		query = query.Where(planPaymentConfigFieldEQ("wechat_mch_id", v))
	}
	if v := strings.TrimSpace(filter.AlipayMchID); v != "" {
		query = query.Where(planPaymentConfigFieldEQ("alipay_mch_id", v))
	}
	if v := strings.TrimSpace(filter.IOSProductID); v != "" {
		query = query.Where(planPaymentConfigFieldEQ("ios_product_id", v))
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := query.
		Order(ent.Asc(plan.FieldSortOrder), ent.Asc(plan.FieldID)).
		Offset(filter.Offset).
		Limit(filter.Limit).
		All(ctx)
	return items, total, err
}

// ListActiveByType 查询当前产品子库中指定类型且处于启用状态（status=1）、未软删除的全部套餐，供 C 端列表展示与缓存。
func (p *PlanProvider) ListActiveByType(ctx context.Context, planType int) ([]*ent.Plan, error) {
	return p.client.Plan.Query().
		Where(
			plan.PlanTypeEQ(planType),
			plan.StatusEQ(sharedmodel.PlanStatusEnabled),
			plan.DeletedAtIsNil(),
		).
		Order(ent.Asc(plan.FieldSortOrder), ent.Asc(plan.FieldID)).
		All(ctx)
}

// GetByIDAndType 按主键 ID 与指定套餐类型查询单条未软删套餐，跨类型访问返回 NotFound。
func (p *PlanProvider) GetByIDAndType(ctx context.Context, id, planType int) (*ent.Plan, error) {
	return p.client.Plan.Query().
		Where(
			plan.IDEQ(id),
			plan.PlanTypeEQ(planType),
			plan.DeletedAtIsNil(),
		).
		Only(ctx)
}

// GetActiveByID 按主键 ID 查询当前产品子库中唯一启用（status=1）且未软删除的套餐，供 C 端详情接口使用。
func (p *PlanProvider) GetActiveByID(ctx context.Context, id int) (*ent.Plan, error) {
	return p.client.Plan.Query().
		Where(
			plan.IDEQ(id),
			plan.StatusEQ(sharedmodel.PlanStatusEnabled),
			plan.DeletedAtIsNil(),
		).
		Only(ctx)
}

// Create 在当前产品子库中新增一条套餐记录。
func (p *PlanProvider) Create(ctx context.Context, input PlanCreateInput) (*ent.Plan, error) {
	params := input.Params
	if params == nil {
		params = map[string]any{}
	}
	info := input.PlanInfo
	if info == nil {
		info = map[string]any{}
	}
	return p.client.Plan.Create().
		SetPlanType(input.PlanType).
		SetCode(input.Code).
		SetName(input.Name).
		SetSubtitle(input.Subtitle).
		SetBadge(input.Badge).
		SetCurrency(input.Currency).
		SetPriceCents(input.PriceCents).
		SetOriginalPriceCents(input.OriginalPriceCents).
		SetAllowCustomPrice(input.AllowCustomPrice).
		SetStatus(input.Status).
		SetSortOrder(input.SortOrder).
		SetPaymentConfig(input.PaymentConfig).
		SetPlanInfo(info).
		SetParams(params).
		SetRemark(input.Remark).
		Save(ctx)
}

// Update 按主键 ID、套餐类型与未软删条件原子更新套餐字段，并返回更新后的最新实体。
func (p *PlanProvider) Update(ctx context.Context, id, planType int, input PlanUpdateInput) (*ent.Plan, error) {
	params := input.Params
	if params == nil {
		params = map[string]any{}
	}
	info := input.PlanInfo
	if info == nil {
		info = map[string]any{}
	}
	affected, err := p.client.Plan.Update().
		Where(
			plan.IDEQ(id),
			plan.PlanTypeEQ(planType),
			plan.DeletedAtIsNil(),
		).
		SetCode(input.Code).
		SetName(input.Name).
		SetSubtitle(input.Subtitle).
		SetBadge(input.Badge).
		SetCurrency(input.Currency).
		SetPriceCents(input.PriceCents).
		SetOriginalPriceCents(input.OriginalPriceCents).
		SetAllowCustomPrice(input.AllowCustomPrice).
		SetStatus(input.Status).
		SetSortOrder(input.SortOrder).
		SetPaymentConfig(input.PaymentConfig).
		SetPlanInfo(info).
		SetParams(params).
		SetRemark(input.Remark).
		SetUpdatedAt(time.Now().UTC()).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, &ent.NotFoundError{}
	}
	return p.GetByIDAndType(ctx, id, planType)
}

// SoftDelete 按主键 ID 与套餐类型执行软删除（写入 deleted_at），仅更新未软删记录并返回受影响行数。
func (p *PlanProvider) SoftDelete(ctx context.Context, id, planType int, deletedAt time.Time) (int, error) {
	return p.client.Plan.Update().
		Where(
			plan.IDEQ(id),
			plan.PlanTypeEQ(planType),
			plan.DeletedAtIsNil(),
		).
		SetDeletedAt(deletedAt).
		SetUpdatedAt(deletedAt).
		Save(ctx)
}

// planPaymentConfigFieldEQ 构造命中 PostgreSQL payment_config->>'<field>' 部分表达式二级索引的精确等值谓词。
func planPaymentConfigFieldEQ(jsonKey, value string) predicate.Plan {
	return predicate.Plan(func(s *sql.Selector) {
		s.Where(sql.P(func(b *sql.Builder) {
			col := s.C(plan.FieldPaymentConfig)
			b.WriteString("COALESCE(").WriteString(col).WriteString("->>'").WriteString(jsonKey).WriteString("', '') <> '' AND (")
			b.WriteString(col).WriteString("->>'").WriteString(jsonKey).WriteString("') = ").Arg(value)
		}))
	})
}
