package coupon

import (
	"context"
	"time"

	"project.com/data/product/ent"
	"project.com/data/product/ent/couponusage"
	sharedmodel "project.com/model"
)

// UsageListFilter 描述后台分页查询优惠券使用记录的过滤条件。
type UsageListFilter struct {
	CouponID *int
	UserID   *int
	OrderNo  string
	Status   *int
	Offset   int
	Limit    int
}

// CouponUsageProvider 封装 coupon_usages 表的核销记录写入、退款退回更新与分页查询能力。
type CouponUsageProvider struct {
	client *ent.Client
}

// NewCouponUsageProvider 基于产品子库 Ent 客户端构造优惠券使用记录 Provider。
func NewCouponUsageProvider(client *ent.Client) *CouponUsageProvider {
	return &CouponUsageProvider{client: client}
}

// List 按优惠券 ID、用户 ID、订单号与状态分页查询优惠券使用记录。
func (p *CouponUsageProvider) List(ctx context.Context, filter UsageListFilter) ([]*ent.CouponUsage, int, error) {
	query := p.client.CouponUsage.Query()
	if filter.CouponID != nil && *filter.CouponID > 0 {
		query = query.Where(couponusage.CouponIDEQ(*filter.CouponID))
	}
	if filter.UserID != nil && *filter.UserID > 0 {
		query = query.Where(couponusage.UserIDEQ(*filter.UserID))
	}
	if filter.OrderNo != "" {
		query = query.Where(couponusage.OrderNoEQ(filter.OrderNo))
	}
	if filter.Status != nil {
		query = query.Where(couponusage.StatusEQ(*filter.Status))
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := query.
		Order(ent.Desc(couponusage.FieldID)).
		Offset(filter.Offset).
		Limit(filter.Limit).
		All(ctx)
	return items, total, err
}

// UsageCreateInput 描述写入单条优惠券核销记录所需的全部字段。
type UsageCreateInput struct {
	CouponID      int
	UserCouponID  int
	UserID        int
	OrderNo       string
	DiscountCents int64
	UsedAt        time.Time
}

// Create 新增一条优惠券支付核销使用记录。
func (p *CouponUsageProvider) Create(ctx context.Context, input UsageCreateInput) (*ent.CouponUsage, error) {
	return p.client.CouponUsage.Create().
		SetCouponID(input.CouponID).
		SetUserCouponID(input.UserCouponID).
		SetUserID(input.UserID).
		SetOrderNo(input.OrderNo).
		SetDiscountCents(input.DiscountCents).
		SetStatus(sharedmodel.CouponUsageStatusUsed).
		SetUsedAt(input.UsedAt).
		Save(ctx)
}

// MarkRefundedByOrderNo 将指定订单对应的核销记录标记为已退款原路退回（status=2）。
func (p *CouponUsageProvider) MarkRefundedByOrderNo(ctx context.Context, orderNo string, refundedAt time.Time) (int, error) {
	return p.client.CouponUsage.Update().
		Where(
			couponusage.OrderNoEQ(orderNo),
			couponusage.StatusEQ(sharedmodel.CouponUsageStatusUsed),
		).
		SetStatus(sharedmodel.CouponUsageStatusRefunded).
		SetRefundedAt(refundedAt).
		Save(ctx)
}

// HasActiveUsage 检查指定用户在目标优惠券模板下是否存在任意有效核销记录（用于精准维护已使用人数）。
func (p *CouponUsageProvider) HasActiveUsage(ctx context.Context, couponID, userID int) (bool, error) {
	return p.client.CouponUsage.Query().
		Where(
			couponusage.CouponIDEQ(couponID),
			couponusage.UserIDEQ(userID),
			couponusage.StatusEQ(sharedmodel.CouponUsageStatusUsed),
		).
		Exist(ctx)
}
