package data

import (
	"context"
	"strings"
	"time"

	"project.com/data/default/ent"
	"project.com/data/default/ent/paymentaccount"
	sharedmodel "project.com/model"
)

// PaymentAccountCreateInput 描述创建主库全局支付账号所需的全部字段。
type PaymentAccountCreateInput struct {
	Provider  int
	Code      string
	Name      string
	MchID     string
	AppID     string
	SignMode  int
	IsSandbox bool
	Config    sharedmodel.PaymentAccountConfig
	Status    int
	Remark    string
}

// PaymentAccountUpdateInput 描述更新主库全局支付账号所需的字段集合。
type PaymentAccountUpdateInput struct {
	Name      string
	MchID     string
	AppID     string
	SignMode  int
	IsSandbox bool
	Config    sharedmodel.PaymentAccountConfig
	Status    int
	Remark    string
}

// PaymentAccountListFilter 描述管理后台分页查询支付账号池的过滤条件。
type PaymentAccountListFilter struct {
	Provider *int
	Status   *int
	Keyword  string
	Offset   int
	Limit    int
}

// PaymentAccountSnapshot 描述脱离开 Ent 类型依赖的全局支付账号快照，供各服务仓储层向业务层透传。
type PaymentAccountSnapshot struct {
	ID        int
	Provider  int
	Code      string
	Name      string
	MchID     string
	AppID     string
	SignMode  int
	IsSandbox bool
	Status    int
	Config    sharedmodel.PaymentAccountConfig
	UpdatedAt time.Time
}

// ToSnapshot 将 Ent 支付账号实体转换为零 Ent 依赖的共享快照结构。
func ToPaymentAccountSnapshot(row *ent.PaymentAccount) *PaymentAccountSnapshot {
	if row == nil {
		return nil
	}
	return &PaymentAccountSnapshot{
		ID:        row.ID,
		Provider:  row.Provider,
		Code:      row.Code,
		Name:      row.Name,
		MchID:     row.MchID,
		AppID:     row.AppID,
		SignMode:  row.SignMode,
		IsSandbox: row.IsSandbox,
		Status:    row.Status,
		Config:    row.Config,
		UpdatedAt: row.UpdatedAt,
	}
}

// PaymentAccountProvider 封装主库 payment_accounts 全局支付账号池表的增删改查能力。
type PaymentAccountProvider struct {
	client *ent.Client
}

// NewPaymentAccountProvider 基于主库 Data 构造支付账号池 Provider。
func NewPaymentAccountProvider(data *Data) *PaymentAccountProvider {
	return &PaymentAccountProvider{client: data.client}
}

// Create 新增一条全局支付账号记录。
func (p *PaymentAccountProvider) Create(ctx context.Context, input PaymentAccountCreateInput) (*ent.PaymentAccount, error) {
	return p.client.PaymentAccount.Create().
		SetProvider(input.Provider).
		SetCode(strings.TrimSpace(input.Code)).
		SetName(strings.TrimSpace(input.Name)).
		SetMchID(strings.TrimSpace(input.MchID)).
		SetAppID(strings.TrimSpace(input.AppID)).
		SetSignMode(input.SignMode).
		SetIsSandbox(input.IsSandbox).
		SetConfig(input.Config).
		SetStatus(input.Status).
		SetRemark(strings.TrimSpace(input.Remark)).
		Save(ctx)
}

// Update 更新指定 ID 的全局支付账号配置与启停状态。
func (p *PaymentAccountProvider) Update(ctx context.Context, id int, input PaymentAccountUpdateInput) (*ent.PaymentAccount, error) {
	return p.client.PaymentAccount.UpdateOneID(id).
		SetName(strings.TrimSpace(input.Name)).
		SetMchID(strings.TrimSpace(input.MchID)).
		SetAppID(strings.TrimSpace(input.AppID)).
		SetSignMode(input.SignMode).
		SetIsSandbox(input.IsSandbox).
		SetConfig(input.Config).
		SetStatus(input.Status).
		SetRemark(strings.TrimSpace(input.Remark)).
		SetUpdatedAt(time.Now().UTC()).
		Save(ctx)
}

// Delete 删除指定 ID 的全局支付账号。
func (p *PaymentAccountProvider) Delete(ctx context.Context, id int) error {
	return p.client.PaymentAccount.DeleteOneID(id).Exec(ctx)
}

// GetByID 按主键 ID 查询单条全局支付账号。
func (p *PaymentAccountProvider) GetByID(ctx context.Context, id int) (*ent.PaymentAccount, error) {
	return p.client.PaymentAccount.Get(ctx, id)
}

// GetByCode 按全局唯一编码查询单条支付账号。
func (p *PaymentAccountProvider) GetByCode(ctx context.Context, code string) (*ent.PaymentAccount, error) {
	return p.client.PaymentAccount.Query().
		Where(paymentaccount.CodeEQ(strings.TrimSpace(code))).
		Only(ctx)
}

// FindEnabledByProviderAndAppID 按渠道与 AppID 查找启用中的支付账号（用于无 account_code 兜底回调反查）。
func (p *PaymentAccountProvider) FindEnabledByProviderAndAppID(ctx context.Context, provider int, appID string) (*ent.PaymentAccount, error) {
	return p.client.PaymentAccount.Query().
		Where(
			paymentaccount.ProviderEQ(provider),
			paymentaccount.AppIDEQ(strings.TrimSpace(appID)),
			paymentaccount.StatusEQ(sharedmodel.PaymentAccountStatusEnabled),
		).
		Order(ent.Asc(paymentaccount.FieldID)).
		First(ctx)
}

// List 按渠道、状态与关键字分页查询全局支付账号列表。
func (p *PaymentAccountProvider) List(ctx context.Context, filter PaymentAccountListFilter) ([]*ent.PaymentAccount, int, error) {
	query := p.client.PaymentAccount.Query()
	if filter.Provider != nil && *filter.Provider > 0 {
		query = query.Where(paymentaccount.ProviderEQ(*filter.Provider))
	}
	if filter.Status != nil {
		query = query.Where(paymentaccount.StatusEQ(*filter.Status))
	}
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		query = query.Where(paymentaccount.Or(
			paymentaccount.CodeContainsFold(kw),
			paymentaccount.NameContainsFold(kw),
			paymentaccount.AppIDContainsFold(kw),
			paymentaccount.MchIDContainsFold(kw),
		))
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := query.
		Order(ent.Desc(paymentaccount.FieldID)).
		Offset(filter.Offset).
		Limit(filter.Limit).
		All(ctx)
	return items, total, err
}

// ListEnabledByProvider 查询指定渠道下全部启用中的支付账号，供产品渠道配置与套餐下拉选择使用。
func (p *PaymentAccountProvider) ListEnabledByProvider(ctx context.Context, provider int) ([]*ent.PaymentAccount, error) {
	query := p.client.PaymentAccount.Query().
		Where(paymentaccount.StatusEQ(sharedmodel.PaymentAccountStatusEnabled))
	if provider > 0 {
		query = query.Where(paymentaccount.ProviderEQ(provider))
	}
	return query.Order(ent.Asc(paymentaccount.FieldID)).All(ctx)
}
