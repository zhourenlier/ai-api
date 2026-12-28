package commerce

import (
	"context"
	"strings"

	defaultdata "project.com/data/default"
	"project.com/data/default/ent"
	productdata "project.com/data/product"
	sharedmodel "project.com/model"
	"project.com/services/admin/model"
)

// PaymentAccountRepository 定义管理端主库全局支付账号池与产品子库支付渠道设置的仓储接口。
type PaymentAccountRepository interface {
	ListAccounts(ctx context.Context, filter model.AdminPaymentAccountListFilter, page model.Page) ([]*model.AdminPaymentAccountRecord, int, error)
	ListEnabledOptions(ctx context.Context, provider int) ([]model.AdminPaymentAccountOption, error)
	GetAccountByID(ctx context.Context, id int) (*model.AdminPaymentAccountRecord, error)
	GetAccountByCode(ctx context.Context, code string) (*model.AdminPaymentAccountRecord, error)
	CreateAccount(ctx context.Context, input model.AdminPaymentAccountWrite) (*model.AdminPaymentAccountRecord, error)
	UpdateAccount(ctx context.Context, id int, input model.AdminPaymentAccountWrite) (*model.AdminPaymentAccountRecord, error)
	DeleteAccount(ctx context.Context, id int) error
	GetProductPaymentChannels(ctx context.Context, productID int) (sharedmodel.PaymentChannelsSetting, error)
	SaveProductPaymentChannels(ctx context.Context, productID int, value sharedmodel.PaymentChannelsSetting, updatedBy *int) (sharedmodel.PaymentChannelsSetting, error)
}

type paymentAccountRepo struct {
	accounts *defaultdata.PaymentAccountProvider
	manager  *productdata.ProductDBManager
}

// NewPaymentAccountRepository 构造管理端全局支付账号池与产品支付渠道仓储实现。
func NewPaymentAccountRepository(
	accounts *defaultdata.PaymentAccountProvider,
	manager *productdata.ProductDBManager,
) PaymentAccountRepository {
	return &paymentAccountRepo{accounts: accounts, manager: manager}
}

// ListAccounts 分页查询主库全局支付账号池列表。
func (r *paymentAccountRepo) ListAccounts(ctx context.Context, filter model.AdminPaymentAccountListFilter, page model.Page) ([]*model.AdminPaymentAccountRecord, int, error) {
	items, total, err := r.accounts.List(ctx, defaultdata.PaymentAccountListFilter{
		Provider: filter.Provider,
		Status:   filter.Status,
		Keyword:  filter.Keyword,
		Offset:   page.Offset(),
		Limit:    page.PageSize,
	})
	if err != nil {
		return nil, 0, mapMasterError(err)
	}
	out := make([]*model.AdminPaymentAccountRecord, 0, len(items))
	for _, item := range items {
		out = append(out, toAdminPaymentAccountRecord(item))
	}
	return out, total, nil
}

// ListEnabledOptions 查询指定渠道下全部启用中的支付账号选项列表。
func (r *paymentAccountRepo) ListEnabledOptions(ctx context.Context, provider int) ([]model.AdminPaymentAccountOption, error) {
	items, err := r.accounts.ListEnabledByProvider(ctx, provider)
	if err != nil {
		return nil, mapMasterError(err)
	}
	out := make([]model.AdminPaymentAccountOption, 0, len(items))
	for _, item := range items {
		out = append(out, model.AdminPaymentAccountOption{
			ID:        item.ID,
			Provider:  item.Provider,
			Code:      item.Code,
			Name:      item.Name,
			AppID:     item.AppID,
			MchID:     item.MchID,
			IsSandbox: item.IsSandbox,
		})
	}
	return out, nil
}

// GetAccountByID 按主键 ID 查询单条全局支付账号。
func (r *paymentAccountRepo) GetAccountByID(ctx context.Context, id int) (*model.AdminPaymentAccountRecord, error) {
	item, err := r.accounts.GetByID(ctx, id)
	if err != nil {
		return nil, mapMasterError(err)
	}
	return toAdminPaymentAccountRecord(item), nil
}

// GetAccountByCode 按唯一编码查询单条全局支付账号。
func (r *paymentAccountRepo) GetAccountByCode(ctx context.Context, code string) (*model.AdminPaymentAccountRecord, error) {
	item, err := r.accounts.GetByCode(ctx, code)
	if err != nil {
		return nil, mapMasterError(err)
	}
	return toAdminPaymentAccountRecord(item), nil
}

// CreateAccount 新增一条主库全局支付账号记录。
func (r *paymentAccountRepo) CreateAccount(ctx context.Context, input model.AdminPaymentAccountWrite) (*model.AdminPaymentAccountRecord, error) {
	item, err := r.accounts.Create(ctx, defaultdata.PaymentAccountCreateInput{
		Provider:  input.Provider,
		Code:      input.Code,
		Name:      input.Name,
		MchID:     input.MchID,
		AppID:     input.AppID,
		SignMode:  input.SignMode,
		IsSandbox: input.IsSandbox,
		Config:    input.Config,
		Status:    input.Status,
		Remark:    input.Remark,
	})
	if err != nil {
		return nil, mapMasterError(err)
	}
	return toAdminPaymentAccountRecord(item), nil
}

// UpdateAccount 更新指定 ID 的全局支付账号记录。
func (r *paymentAccountRepo) UpdateAccount(ctx context.Context, id int, input model.AdminPaymentAccountWrite) (*model.AdminPaymentAccountRecord, error) {
	item, err := r.accounts.Update(ctx, id, defaultdata.PaymentAccountUpdateInput{
		Name:      input.Name,
		MchID:     input.MchID,
		AppID:     input.AppID,
		SignMode:  input.SignMode,
		IsSandbox: input.IsSandbox,
		Config:    input.Config,
		Status:    input.Status,
		Remark:    input.Remark,
	})
	if err != nil {
		return nil, mapMasterError(err)
	}
	return toAdminPaymentAccountRecord(item), nil
}

// DeleteAccount 删除指定 ID 的全局支付账号记录。
func (r *paymentAccountRepo) DeleteAccount(ctx context.Context, id int) error {
	return mapMasterError(r.accounts.Delete(ctx, id))
}

// GetProductPaymentChannels 读取指定产品子库 settings.payment_channels 配置。
func (r *paymentAccountRepo) GetProductPaymentChannels(ctx context.Context, productID int) (sharedmodel.PaymentChannelsSetting, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return sharedmodel.PaymentChannelsSetting{}, err
	}
	setting, err := db.Settings().GetPaymentChannels(ctx)
	if err != nil {
		return sharedmodel.PaymentChannelsSetting{}, mapAdminOrderError(err)
	}
	return setting, nil
}

// SaveProductPaymentChannels 保存指定产品子库 settings.payment_channels 配置。
func (r *paymentAccountRepo) SaveProductPaymentChannels(ctx context.Context, productID int, value sharedmodel.PaymentChannelsSetting, updatedBy *int) (sharedmodel.PaymentChannelsSetting, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return sharedmodel.PaymentChannelsSetting{}, err
	}
	saved, err := db.Settings().SavePaymentChannels(ctx, value, updatedBy)
	if err != nil {
		return sharedmodel.PaymentChannelsSetting{}, mapAdminOrderError(err)
	}
	return saved, nil
}

// toAdminPaymentAccountRecord 将主库 Ent 支付账号实体映射为纯领域记录。
func toAdminPaymentAccountRecord(item *ent.PaymentAccount) *model.AdminPaymentAccountRecord {
	if item == nil {
		return nil
	}
	return &model.AdminPaymentAccountRecord{
		ID:        item.ID,
		Provider:  item.Provider,
		Code:      item.Code,
		Name:      item.Name,
		MchID:     item.MchID,
		AppID:     item.AppID,
		SignMode:  item.SignMode,
		IsSandbox: item.IsSandbox,
		Config:    item.Config,
		Status:    item.Status,
		Remark:    item.Remark,
		CreatedAt: item.CreatedAt,
		UpdatedAt: item.UpdatedAt,
	}
}

// mapMasterError 将主库 Ent 唯一冲突与未找到错误转换为标准管理端业务错误。
func mapMasterError(err error) error {
	if err == nil {
		return nil
	}
	if ent.IsNotFound(err) {
		return model.NewError(model.ErrorNotFound, "PAYMENT_ACCOUNT_NOT_FOUND", "支付账号不存在")
	}
	if ent.IsConstraintError(err) || strings.Contains(strings.ToLower(err.Error()), "duplicate key") {
		return model.NewError(model.ErrorConflict, "PAYMENT_ACCOUNT_CODE_CONFLICT", "支付账号编码已存在")
	}
	return model.NewError(model.ErrorInternal, "INTERNAL_ERROR", "主库支付账号操作失败")
}
