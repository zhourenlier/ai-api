package membership

import (
	"context"
	"time"

	"project.com/data/product/ent"
	"project.com/data/product/ent/membershipgrant"
	sharedmodel "project.com/model"
)

// GrantListFilter 描述分页查询会员套餐授权记录的过滤条件。
type GrantListFilter struct {
	UserID     *int
	SourceType *int
	Status     *int
	OrderNo    string
	Offset     int
	Limit      int
}

// GrantCreateInput 描述写入单条会员版本授权记录所需的全部持久化字段。
type GrantCreateInput struct {
	UserID          int
	SourceType      int
	OrderNo         string
	PlanID          int
	OperatorAdminID int
	Version         int
	IsLifetime      bool
	DurationUnit    string
	DurationValue   int
	GrantedSeconds  int64
	StartAt         time.Time
	EndAt           *time.Time
	Remark          string
}

// MembershipGrantProvider 封装 membership_grants 表的授权记录写入、有效账本查询与退款/管理员撤销能力。
type MembershipGrantProvider struct {
	client *ent.Client
}

// NewMembershipGrantProvider 基于产品子库 Ent 客户端构造会员授权账本 Provider。
func NewMembershipGrantProvider(client *ent.Client) *MembershipGrantProvider {
	return &MembershipGrantProvider{client: client}
}

// List 按用户、授权来源、状态与订单号分页查询会员授权记录列表。
func (p *MembershipGrantProvider) List(ctx context.Context, filter GrantListFilter) ([]*ent.MembershipGrant, int, error) {
	query := p.client.MembershipGrant.Query()
	if filter.UserID != nil && *filter.UserID > 0 {
		query = query.Where(membershipgrant.UserIDEQ(*filter.UserID))
	}
	if filter.SourceType != nil && *filter.SourceType > 0 {
		query = query.Where(membershipgrant.SourceTypeEQ(*filter.SourceType))
	}
	if filter.Status != nil && *filter.Status > 0 {
		query = query.Where(membershipgrant.StatusEQ(*filter.Status))
	}
	if filter.OrderNo != "" {
		query = query.Where(membershipgrant.OrderNoEQ(filter.OrderNo))
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := query.
		Order(ent.Desc(membershipgrant.FieldID)).
		Offset(filter.Offset).
		Limit(filter.Limit).
		All(ctx)
	return items, total, err
}

// ListActiveByUserID 查询指定用户全部未撤销的有效授权记录（按创建时间升序），供会员状态精确重算使用。
func (p *MembershipGrantProvider) ListActiveByUserID(ctx context.Context, userID int) ([]*ent.MembershipGrant, error) {
	return p.client.MembershipGrant.Query().
		Where(
			membershipgrant.UserIDEQ(userID),
			membershipgrant.StatusEQ(sharedmodel.MembershipGrantStatusActive),
		).
		Order(ent.Asc(membershipgrant.FieldCreatedAt), ent.Asc(membershipgrant.FieldID)).
		All(ctx)
}

// GetByID 按主键 ID 查询单条会员授权记录。
func (p *MembershipGrantProvider) GetByID(ctx context.Context, id int) (*ent.MembershipGrant, error) {
	return p.client.MembershipGrant.Get(ctx, id)
}

// GetByOrderNo 按正式订单号查询该订单生成的会员授权记录（用于队列幂等检查与退款回收定位）。
func (p *MembershipGrantProvider) GetByOrderNo(ctx context.Context, orderNo string) (*ent.MembershipGrant, error) {
	return p.client.MembershipGrant.Query().
		Where(membershipgrant.OrderNoEQ(orderNo)).
		Only(ctx)
}

// Create 新增一条有效状态的会员版本授权记录。
func (p *MembershipGrantProvider) Create(ctx context.Context, input GrantCreateInput) (*ent.MembershipGrant, error) {
	builder := p.client.MembershipGrant.Create().
		SetUserID(input.UserID).
		SetSourceType(input.SourceType).
		SetOrderNo(input.OrderNo).
		SetPlanID(input.PlanID).
		SetOperatorAdminID(input.OperatorAdminID).
		SetVersion(input.Version).
		SetIsLifetime(input.IsLifetime).
		SetDurationUnit(input.DurationUnit).
		SetDurationValue(input.DurationValue).
		SetGrantedSeconds(input.GrantedSeconds).
		SetStartAt(input.StartAt).
		SetStatus(sharedmodel.MembershipGrantStatusActive).
		SetRemark(input.Remark)
	if input.EndAt != nil {
		builder.SetEndAt(*input.EndAt)
	}
	return builder.Save(ctx)
}

// RevokeByID 将指定有效授权记录标记为已回收（status=2），返回受影响行数。
func (p *MembershipGrantProvider) RevokeByID(ctx context.Context, id, operatorAdminID int, remark string, revokedAt time.Time) (int, error) {
	upd := p.client.MembershipGrant.Update().
		Where(
			membershipgrant.IDEQ(id),
			membershipgrant.StatusEQ(sharedmodel.MembershipGrantStatusActive),
		).
		SetStatus(sharedmodel.MembershipGrantStatusRevoked).
		SetRevokedAt(revokedAt).
		SetUpdatedAt(revokedAt)
	if operatorAdminID > 0 {
		upd.SetOperatorAdminID(operatorAdminID)
	}
	if remark != "" {
		upd.SetRemark(remark)
	}
	return upd.Save(ctx)
}

// RevokeByOrderNo 在订单退款异步回收队列中，将关联订单的有效授权记录标记为已回收（status=2）。
func (p *MembershipGrantProvider) RevokeByOrderNo(ctx context.Context, orderNo string, operatorAdminID int, remark string, revokedAt time.Time) (int, error) {
	upd := p.client.MembershipGrant.Update().
		Where(
			membershipgrant.OrderNoEQ(orderNo),
			membershipgrant.StatusEQ(sharedmodel.MembershipGrantStatusActive),
		).
		SetStatus(sharedmodel.MembershipGrantStatusRevoked).
		SetRevokedAt(revokedAt).
		SetUpdatedAt(revokedAt)
	if operatorAdminID > 0 {
		upd.SetOperatorAdminID(operatorAdminID)
	}
	if remark != "" {
		upd.SetRemark(remark)
	}
	return upd.Save(ctx)
}
