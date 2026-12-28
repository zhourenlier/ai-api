// Package coupon 封装单个产品子库中优惠券模板、用户持券与使用记录的数据访问与原子计数能力。
package coupon

import (
	"context"
	stdsql "database/sql"
	"errors"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	entcoupon "project.com/data/product/ent/coupon"
	"project.com/data/product/ent/predicate"
	sharedmodel "project.com/model"
)

// ErrCouponQuotaExhausted 表示优惠券总发放库存已领完，原子扣减条件未命中。
var ErrCouponQuotaExhausted = errors.New("coupon quota exhausted")

// ListFilter 描述管理后台分页筛选未软删优惠券模板的查询条件。
type ListFilter struct {
	Keyword  string
	Status   *int
	IsPublic *bool
	Offset   int
	Limit    int
}

// UpsertInput 描述新增或更新优惠券模板所需的持久化字段。
type UpsertInput struct {
	Code           string
	Name           string
	IsPublic       bool
	ScopeType      int
	PlanTypes      []int
	PlanIDs        []int
	DiscountType   int
	DiscountValue  int64
	MinAmountCents int64
	ClaimStartAt   *time.Time
	ClaimEndAt     *time.Time
	ExpireType     int
	ExpireDays     int
	ExpireAt       *time.Time
	TotalCount     int
	PerUserLimit   int
	Status         int
	Remark         string
}

// CouponProvider 封装 coupons 表的 CRUD、软删除及高并发库存与人数原子计数能力。
type CouponProvider struct {
	client *ent.Client
	sqlDB  *stdsql.DB
}

// NewCouponProvider 基于产品子库 Ent 客户端与底层连接池构造优惠券模板 Provider。
func NewCouponProvider(client *ent.Client, sqlDB *stdsql.DB) *CouponProvider {
	return &CouponProvider{client: client, sqlDB: sqlDB}
}

// List 按关键词、状态与公开属性分页查询未软删优惠券模板。
func (p *CouponProvider) List(ctx context.Context, filter ListFilter) ([]*ent.Coupon, int, error) {
	query := p.client.Coupon.Query().Where(entcoupon.DeletedAtIsNil())
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		query = query.Where(entcoupon.Or(
			entcoupon.NameContainsFold(kw),
			entcoupon.CodeContainsFold(kw),
		))
	}
	if filter.Status != nil {
		query = query.Where(entcoupon.StatusEQ(*filter.Status))
	}
	if filter.IsPublic != nil {
		query = query.Where(entcoupon.IsPublicEQ(*filter.IsPublic))
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := query.
		Order(ent.Desc(entcoupon.FieldID)).
		Offset(filter.Offset).
		Limit(filter.Limit).
		All(ctx)
	return items, total, err
}

// ListPublicClaimable 查询当前时刻对 C 端公开可见且处于启用状态、在领取时间窗口内的全部优惠券模板。
func (p *CouponProvider) ListPublicClaimable(ctx context.Context, now time.Time) ([]*ent.Coupon, error) {
	return p.client.Coupon.Query().
		Where(
			entcoupon.DeletedAtIsNil(),
			entcoupon.StatusEQ(sharedmodel.CouponStatusEnabled),
			entcoupon.IsPublicEQ(true),
			entcoupon.Or(entcoupon.ClaimStartAtIsNil(), entcoupon.ClaimStartAtLTE(now)),
			entcoupon.Or(entcoupon.ClaimEndAtIsNil(), entcoupon.ClaimEndAtGTE(now)),
		).
		Order(ent.Desc(entcoupon.FieldID)).
		All(ctx)
}

// GetByID 按主键 ID 查询单条未软删优惠券模板。
func (p *CouponProvider) GetByID(ctx context.Context, id int) (*ent.Coupon, error) {
	return p.client.Coupon.Query().
		Where(entcoupon.IDEQ(id), entcoupon.DeletedAtIsNil()).
		Only(ctx)
}

// GetByIDForUpdate 在事务内加行锁按主键 ID 查询单条未软删优惠券模板。
func (p *CouponProvider) GetByIDForUpdate(ctx context.Context, id int) (*ent.Coupon, error) {
	return p.client.Coupon.Query().
		Where(
			entcoupon.IDEQ(id),
			entcoupon.DeletedAtIsNil(),
			predicate.Coupon(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
}

// GetByIDs 批量按主键 ID 列表查询优惠券模板（含已软删行，供历史持券与使用记录回显名称与规则）。
func (p *CouponProvider) GetByIDs(ctx context.Context, ids []int) ([]*ent.Coupon, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return p.client.Coupon.Query().Where(entcoupon.IDIn(ids...)).All(ctx)
}

// GetByCode 按业务编码查询单条未软删优惠券模板（供口令兑换与创建查重）。
func (p *CouponProvider) GetByCode(ctx context.Context, code string) (*ent.Coupon, error) {
	return p.client.Coupon.Query().
		Where(entcoupon.CodeEQ(code), entcoupon.DeletedAtIsNil()).
		Only(ctx)
}

// GetByCodeForUpdate 在事务内加行锁按业务编码查询单条未软删优惠券模板。
func (p *CouponProvider) GetByCodeForUpdate(ctx context.Context, code string) (*ent.Coupon, error) {
	return p.client.Coupon.Query().
		Where(
			entcoupon.CodeEQ(code),
			entcoupon.DeletedAtIsNil(),
			predicate.Coupon(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
}

// Create 新增一条优惠券模板记录。
func (p *CouponProvider) Create(ctx context.Context, input UpsertInput) (*ent.Coupon, error) {
	planTypes := input.PlanTypes
	if planTypes == nil {
		planTypes = []int{}
	}
	planIDs := input.PlanIDs
	if planIDs == nil {
		planIDs = []int{}
	}
	builder := p.client.Coupon.Create().
		SetCode(input.Code).
		SetName(input.Name).
		SetIsPublic(input.IsPublic).
		SetScopeType(input.ScopeType).
		SetPlanTypes(planTypes).
		SetPlanIds(planIDs).
		SetDiscountType(input.DiscountType).
		SetDiscountValue(input.DiscountValue).
		SetMinAmountCents(input.MinAmountCents).
		SetExpireType(input.ExpireType).
		SetExpireDays(input.ExpireDays).
		SetTotalCount(input.TotalCount).
		SetPerUserLimit(input.PerUserLimit).
		SetStatus(input.Status).
		SetRemark(input.Remark)
	if input.ClaimStartAt != nil {
		builder.SetClaimStartAt(*input.ClaimStartAt)
	}
	if input.ClaimEndAt != nil {
		builder.SetClaimEndAt(*input.ClaimEndAt)
	}
	if input.ExpireAt != nil {
		builder.SetExpireAt(*input.ExpireAt)
	}
	return builder.Save(ctx)
}

// Update 按主键 ID 原子更新未软删优惠券模板规则配置，并返回更新后的最新实体。
func (p *CouponProvider) Update(ctx context.Context, id int, input UpsertInput) (*ent.Coupon, error) {
	planTypes := input.PlanTypes
	if planTypes == nil {
		planTypes = []int{}
	}
	planIDs := input.PlanIDs
	if planIDs == nil {
		planIDs = []int{}
	}
	builder := p.client.Coupon.Update().
		Where(entcoupon.IDEQ(id), entcoupon.DeletedAtIsNil()).
		SetCode(input.Code).
		SetName(input.Name).
		SetIsPublic(input.IsPublic).
		SetScopeType(input.ScopeType).
		SetPlanTypes(planTypes).
		SetPlanIds(planIDs).
		SetDiscountType(input.DiscountType).
		SetDiscountValue(input.DiscountValue).
		SetMinAmountCents(input.MinAmountCents).
		SetExpireType(input.ExpireType).
		SetExpireDays(input.ExpireDays).
		SetTotalCount(input.TotalCount).
		SetPerUserLimit(input.PerUserLimit).
		SetStatus(input.Status).
		SetRemark(input.Remark).
		SetUpdatedAt(time.Now().UTC())
	if input.ClaimStartAt != nil {
		builder.SetClaimStartAt(*input.ClaimStartAt)
	} else {
		builder.ClearClaimStartAt()
	}
	if input.ClaimEndAt != nil {
		builder.SetClaimEndAt(*input.ClaimEndAt)
	} else {
		builder.ClearClaimEndAt()
	}
	if input.ExpireAt != nil {
		builder.SetExpireAt(*input.ExpireAt)
	} else {
		builder.ClearExpireAt()
	}
	affected, err := builder.Save(ctx)
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, &ent.NotFoundError{}
	}
	return p.GetByID(ctx, id)
}

// SoftDelete 对指定未软删优惠券模板执行软删除，保留物理行供历史持券与使用记录展示。
func (p *CouponProvider) SoftDelete(ctx context.Context, id int, deletedAt time.Time) (int, error) {
	return p.client.Coupon.Update().
		Where(entcoupon.IDEQ(id), entcoupon.DeletedAtIsNil()).
		SetDeletedAt(deletedAt).
		SetUpdatedAt(deletedAt).
		Save(ctx)
}

// IncrementClaimed 在事务内加行锁原子校验库存并递增已领取张数（及首次领取时递增领取人数），库存不足时返回 ErrCouponQuotaExhausted。
func (p *CouponProvider) IncrementClaimed(ctx context.Context, id int, isFirstClaimByUser bool) error {
	item, err := p.client.Coupon.Query().
		Where(
			entcoupon.IDEQ(id),
			entcoupon.DeletedAtIsNil(),
			predicate.Coupon(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
	if err != nil {
		return err
	}
	if item.TotalCount > 0 && item.ClaimedCount >= item.TotalCount {
		return ErrCouponQuotaExhausted
	}
	upd := p.client.Coupon.UpdateOneID(id).
		AddClaimedCount(1).
		SetUpdatedAt(time.Now().UTC())
	if isFirstClaimByUser {
		upd.AddClaimedUserCount(1)
	}
	return upd.Exec(ctx)
}

// IncrementUsed 在支付核销事务内原子递增已使用张数（当该用户首次有效核销此券时同步递增已使用人数）。
func (p *CouponProvider) IncrementUsed(ctx context.Context, id int, isFirstUseByUser bool) error {
	upd := p.client.Coupon.UpdateOneID(id).
		AddUsedCount(1).
		SetUpdatedAt(time.Now().UTC())
	if isFirstUseByUser {
		upd.AddUsedUserCount(1)
	}
	return upd.Exec(ctx)
}

// DecrementUsed 在退款原路退券事务内安全扣减已使用张数与已使用人数，最低钳制为 0 防止出现负计数。
func (p *CouponProvider) DecrementUsed(ctx context.Context, id int, decrementUserCount bool) error {
	item, err := p.client.Coupon.Query().
		Where(
			entcoupon.IDEQ(id),
			predicate.Coupon(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
	if err != nil {
		return err
	}
	nextUsed := item.UsedCount - 1
	if nextUsed < 0 {
		nextUsed = 0
	}
	nextUsedUsers := item.UsedUserCount
	if decrementUserCount && nextUsedUsers > 0 {
		nextUsedUsers--
	}
	return p.client.Coupon.UpdateOneID(id).
		SetUsedCount(nextUsed).
		SetUsedUserCount(nextUsedUsers).
		SetUpdatedAt(time.Now().UTC()).
		Exec(ctx)
}
