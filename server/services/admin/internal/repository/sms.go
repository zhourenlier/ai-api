package repository

import (
	"context"

	productdata "project.com/data/product"
	sharedmodel "project.com/model"
	"project.com/services/admin/model"
)

// SMSRepository 定义管理端按产品 ID 查询短信发送流水及读写产品级短信覆盖配置的仓储接口。
type SMSRepository interface {
	ListLogs(ctx context.Context, productID int, filter model.SMSSendLogFilter, page model.Page) ([]sharedmodel.SMSSendLogRecord, int, error)
	GetSMSSetting(ctx context.Context, productID int) (model.ProductSMSSetting, error)
	SaveSMSSetting(ctx context.Context, productID int, value model.ProductSMSSetting, updatedBy *int) (model.ProductSMSSetting, error)
}

type smsRepository struct {
	manager *productdata.ProductDBManager
}

// NewSMSRepository 创建管理端多产品短信流水与配置仓储实现。
func NewSMSRepository(manager *productdata.ProductDBManager) SMSRepository {
	return &smsRepository{manager: manager}
}

// ListLogs 按整数 productID 分页查询目标产品子库中的 sms_send_logs 分区表记录。
func (r *smsRepository) ListLogs(ctx context.Context, productID int, filter model.SMSSendLogFilter, page model.Page) ([]sharedmodel.SMSSendLogRecord, int, error) {
	db, err := OpenProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, 0, err
	}
	items, total, err := db.SMSSendLogs().List(ctx, productdata.SMSSendLogFilter{
		Phone:     filter.Phone,
		Scene:     filter.Scene,
		Status:    filter.Status,
		Provider:  filter.Provider,
		MessageID: filter.MessageID,
		StartAt:   filter.StartAt,
		EndAt:     filter.EndAt,
		Page:      page.Page,
		PageSize:  page.PageSize,
	})
	if err != nil {
		return nil, 0, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
	return items, total, nil
}

// GetSMSSetting 按整数 productID 读取目标产品子库 settings.sms 覆盖配置。
func (r *smsRepository) GetSMSSetting(ctx context.Context, productID int) (model.ProductSMSSetting, error) {
	db, err := OpenProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.ProductSMSSetting{}, err
	}
	item, err := db.Settings().GetSMS(ctx)
	if err != nil {
		return model.ProductSMSSetting{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
	return item, nil
}

// SaveSMSSetting 按整数 productID 幂等保存目标产品子库 settings.sms 覆盖配置。
func (r *smsRepository) SaveSMSSetting(ctx context.Context, productID int, value model.ProductSMSSetting, updatedBy *int) (model.ProductSMSSetting, error) {
	db, err := OpenProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.ProductSMSSetting{}, err
	}
	saved, err := db.Settings().SaveSMS(ctx, value, updatedBy)
	if err != nil {
		return model.ProductSMSSetting{}, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
	return saved, nil
}
