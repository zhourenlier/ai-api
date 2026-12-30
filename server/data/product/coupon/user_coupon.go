package coupon

import (
	"context"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/predicate"
	"project.com/data/product/ent/usercoupon"
	sharedmodel "project.com/model"
)

// UserCouponListFilter 描述分页查询用户持券列表（后台或 C 端我的优惠券）的过滤条件。
type UserCouponListFilter struct {
	UserID   *int
	CouponID *int
	Status   *int
	Expired  *bool
	Now      time.Time
	Offset   int
	Limit    int
}

// UserCouponProvider 封装 user_coupons 表的领券写入、订单占用、核销、退款原路退回与失效作废能力。
type UserCouponProvider struct {
	client *ent.Client
}

// NewUserCouponProvider 基于产品子库 Ent 客户端构造用户持券 Provider。
func NewUserCouponProvider(client *ent.Client) *UserCouponProvider {
	return &UserCouponProvider{client: client}
}

// List 按用户、优惠券模板、状态及是否过期分页查询用户持券列表。
func (p *UserCouponProvider) List(ctx context.Context, filter UserCouponListFilter) ([]*ent.UserCoupon, int, error) {
	query := p.client.UserCoupon.Query()
	if filter.UserID != nil && *filter.UserID > 0 {
		query = query.Where(usercoupon.UserIDEQ(*filter.UserID))
	}
	if filter.CouponID != nil && *filter.CouponID > 0 {
		query = query.Where(usercoupon.CouponIDEQ(*filter.CouponID))
	}
	if filter.Status != nil {
		query = query.Where(usercoupon.StatusEQ(*filter.Status))
	}
	if filter.Expired != nil && !filter.Now.IsZero() {
		if *filter.Expired {
			query = query.Where(usercoupon.ExpireAtLTE(filter.Now))
		} else {
			query = query.Where(usercoupon.ExpireAtGT(filter.Now))
		}
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	if filter.UserID != nil && *filter.UserID > 0 && filter.Status != nil {
		query = query.Order(ent.Asc(usercoupon.FieldExpireAt))
	} else {
		query = query.Order(ent.Desc(usercoupon.FieldID))
	}
	items, err := query.
		Offset(filter.Offset).
		Limit(filter.Limit).
		All(ctx)
	return items, total, err
}

// GetByID 按主键 ID 查询单张用户持券记录（命中各分区复合主键首列 id 索引）。
func (p *UserCouponProvider) GetByID(ctx context.Context, id int) (*ent.UserCoupon, error) {
	return p.client.UserCoupon.Query().Where(usercoupon.IDEQ(id)).Only(ctx)
}

// GetByUserAndID 按用户 ID 与持券主键查询单张记录，触发 PostgreSQL Hash 单分区裁剪（1/20）。
func (p *UserCouponProvider) GetByUserAndID(ctx context.Context, userID, id int) (*ent.UserCoupon, error) {
	return p.client.UserCoupon.Query().
		Where(usercoupon.UserIDEQ(userID), usercoupon.IDEQ(id)).
		Only(ctx)
}

// GetByIDForUpdate 在事务内加行级悲观锁查询单张用户持券记录，防止并发下单双花或并发核销冲突。
func (p *UserCouponProvider) GetByIDForUpdate(ctx context.Context, id int) (*ent.UserCoupon, error) {
	return p.client.UserCoupon.Query().
		Where(
			usercoupon.IDEQ(id),
			predicate.UserCoupon(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
}

// GetByUserAndIDForUpdate 在事务内按用户 ID 与持券主键裁剪单分区（1/20）并加行级悲观锁查询。
func (p *UserCouponProvider) GetByUserAndIDForUpdate(ctx context.Context, userID, id int) (*ent.UserCoupon, error) {
	return p.client.UserCoupon.Query().
		Where(
			usercoupon.UserIDEQ(userID),
			usercoupon.IDEQ(id),
			predicate.UserCoupon(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
}

// CountByCouponAndUser 统计指定用户已领取某优惠券模板的总张数（用于校验限领与是否首次领取人数）。
func (p *UserCouponProvider) CountByCouponAndUser(ctx context.Context, couponID, userID int) (int, error) {
	return p.client.UserCoupon.Query().
		Where(usercoupon.CouponIDEQ(couponID), usercoupon.UserIDEQ(userID)).
		Count(ctx)
}

// Create 为指定用户新增一张未使用的优惠券实例。
func (p *UserCouponProvider) Create(ctx context.Context, couponID, userID int, expireAt, claimedAt time.Time) (*ent.UserCoupon, error) {
	return p.client.UserCoupon.Create().
		SetCouponID(couponID).
		SetUserID(userID).
		SetStatus(sharedmodel.UserCouponStatusUnused).
		SetOrderNo("").
		SetExpireAt(expireAt).
		SetClaimedAt(claimedAt).
		Save(ctx)
}

// LockForOrder 在创建临时订单事务内按单分区裁剪（user_id + id）将未使用的用户券原子标记为待付单占用中（status=1）。
func (p *UserCouponProvider) LockForOrder(ctx context.Context, userID, id int, orderNo string, now time.Time) (int, error) {
	return p.client.UserCoupon.Update().
		Where(
			usercoupon.UserIDEQ(userID),
			usercoupon.IDEQ(id),
			usercoupon.StatusEQ(sharedmodel.UserCouponStatusUnused),
			usercoupon.ExpireAtGT(now),
		).
		SetStatus(sharedmodel.UserCouponStatusLocked).
		SetOrderNo(orderNo).
		SetUpdatedAt(now).
		Save(ctx)
}

// MarkUsed 在支付成功事务内按单分区裁剪（user_id + id）将已占用的用户券标记为已核销（status=2）。
func (p *UserCouponProvider) MarkUsed(ctx context.Context, userID, id int, orderNo string, usedAt time.Time) (int, error) {
	return p.client.UserCoupon.Update().
		Where(
			usercoupon.UserIDEQ(userID),
			usercoupon.IDEQ(id),
			usercoupon.OrderNoEQ(orderNo),
			usercoupon.StatusEQ(sharedmodel.UserCouponStatusLocked),
		).
		SetStatus(sharedmodel.UserCouponStatusUsed).
		SetUsedAt(usedAt).
		SetUpdatedAt(usedAt).
		Save(ctx)
}

// ReturnFromRefund 在正式订单退款队列事务内按单分区裁剪（user_id + id）将已核销优惠券原路退回为未使用（status=0）。
func (p *UserCouponProvider) ReturnFromRefund(ctx context.Context, userID, id int, orderNo string, now time.Time) (int, error) {
	return p.client.UserCoupon.Update().
		Where(
			usercoupon.UserIDEQ(userID),
			usercoupon.IDEQ(id),
			usercoupon.OrderNoEQ(orderNo),
			usercoupon.StatusEQ(sharedmodel.UserCouponStatusUsed),
		).
		SetStatus(sharedmodel.UserCouponStatusUnused).
		SetOrderNo("").
		ClearUsedAt().
		SetUpdatedAt(now).
		Save(ctx)
}

// RevokeSingle 由管理后台紧急作废单张未使用的用户优惠券（status=0 -> 3），返回受影响行数。
func (p *UserCouponProvider) RevokeSingle(ctx context.Context, id int, now time.Time) (int, error) {
	return p.client.UserCoupon.Update().
		Where(
			usercoupon.IDEQ(id),
			usercoupon.StatusEQ(sharedmodel.UserCouponStatusUnused),
		).
		SetStatus(sharedmodel.UserCouponStatusInvalid).
		SetUpdatedAt(now).
		Save(ctx)
}

// InvalidateByIDs 在 3 天未支付临时订单清理事务内，将绑定的占用中优惠券批量置为失效（status=3，绝不回退为未使用）。
func (p *UserCouponProvider) InvalidateByIDs(ctx context.Context, ids []int, now time.Time) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	return p.client.UserCoupon.Update().
		Where(
			usercoupon.IDIn(ids...),
			usercoupon.StatusEQ(sharedmodel.UserCouponStatusLocked),
		).
		SetStatus(sharedmodel.UserCouponStatusInvalid).
		SetUpdatedAt(now).
		Save(ctx)
}
