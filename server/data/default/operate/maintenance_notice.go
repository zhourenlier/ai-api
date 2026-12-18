package operate

import (
	"context"
	"errors"

	data "project.com/data/default"
	"project.com/data/default/ent"
	sharedmodel "project.com/model"
)

var (
	// ErrProductNotFound 表示维护通知关联的目标产品在主库不存在。
	ErrProductNotFound = errors.New("product not found")
	// ErrMaintenanceNoticeNotFound 表示目标维护通知不存在。
	ErrMaintenanceNoticeNotFound = errors.New("maintenance notice not found")
	// ErrMaintenanceAlreadyActive 表示同一产品下已存在另一条开启中的维护通知。
	ErrMaintenanceAlreadyActive = errors.New("maintenance notice already active for product")
	// ErrMaintenanceActiveProtected 表示开启中的维护通知禁止直接删除。
	ErrMaintenanceActiveProtected = errors.New("active maintenance notice cannot be deleted")
)

// MaintenanceNoticeOperateProvider 负责在单一主库事务内编排单产品维护通知的跨表校验与写操作。
type MaintenanceNoticeOperateProvider struct{ data *data.Data }

// NewMaintenanceNoticeOperateProvider 创建单产品维护通知跨表事务编排 Provider。
func NewMaintenanceNoticeOperateProvider(dataLayer *data.Data) *MaintenanceNoticeOperateProvider {
	return &MaintenanceNoticeOperateProvider{data: dataLayer}
}

// Create 在单一事务内校验产品存在及同产品唯一开启约束后创建维护通知。
func (p *MaintenanceNoticeOperateProvider) Create(ctx context.Context, input data.MaintenanceNoticeWriteInput) (*ent.MaintenanceNotice, error) {
	var created *ent.MaintenanceNotice
	err := p.data.WithTransactionProviders(ctx, func(tx *data.TransactionProviders) error {
		if _, err := tx.Products.GetByID(ctx, input.ProductID); err != nil {
			if ent.IsNotFound(err) {
				return ErrProductNotFound
			}
			return err
		}
		if input.Status == sharedmodel.MaintenanceStatusEnabled {
			exists, err := tx.MaintenanceNotices.HasOtherEnabled(ctx, input.ProductID, 0)
			if err != nil {
				return err
			}
			if exists {
				return ErrMaintenanceAlreadyActive
			}
		}
		saved, err := tx.MaintenanceNotices.Create(ctx, input)
		if err != nil {
			return err
		}
		created = saved
		return nil
	})
	return created, err
}

// Update 在单一事务内校验同产品唯一开启约束后更新维护通知。
func (p *MaintenanceNoticeOperateProvider) Update(ctx context.Context, id int, input data.MaintenanceNoticeWriteInput) (*ent.MaintenanceNotice, error) {
	var updated *ent.MaintenanceNotice
	err := p.data.WithTransactionProviders(ctx, func(tx *data.TransactionProviders) error {
		current, err := tx.MaintenanceNotices.GetByID(ctx, id)
		if err != nil {
			if ent.IsNotFound(err) {
				return ErrMaintenanceNoticeNotFound
			}
			return err
		}
		if input.Status == sharedmodel.MaintenanceStatusEnabled {
			exists, err := tx.MaintenanceNotices.HasOtherEnabled(ctx, current.ProductID, current.ID)
			if err != nil {
				return err
			}
			if exists {
				return ErrMaintenanceAlreadyActive
			}
		}
		saved, err := tx.MaintenanceNotices.Update(ctx, id, input)
		if err != nil {
			return err
		}
		updated = saved
		return nil
	})
	return updated, err
}

// Delete 在单一事务内校验维护通知已关闭后再删除；开启中的通知直接返回保护错误。
func (p *MaintenanceNoticeOperateProvider) Delete(ctx context.Context, id int) error {
	return p.data.WithTransactionProviders(ctx, func(tx *data.TransactionProviders) error {
		current, err := tx.MaintenanceNotices.GetByID(ctx, id)
		if err != nil {
			if ent.IsNotFound(err) {
				return ErrMaintenanceNoticeNotFound
			}
			return err
		}
		if current.Status == sharedmodel.MaintenanceStatusEnabled {
			return ErrMaintenanceActiveProtected
		}
		return tx.MaintenanceNotices.Delete(ctx, id)
	})
}
