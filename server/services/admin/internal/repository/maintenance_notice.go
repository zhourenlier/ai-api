package repository

import (
	"context"
	"errors"

	data "project.com/data/default"
	"project.com/data/default/ent"
	"project.com/data/default/operate"
	"project.com/services/admin/model"
)

// MaintenanceNoticeRepository 定义单产品维护通知的持久化访问接口。
type MaintenanceNoticeRepository interface {
	List(ctx context.Context, productID *int, allowedIDs []int, status *int, page model.Page) ([]model.MaintenanceNotice, int, error)
	GetByID(ctx context.Context, id int) (model.MaintenanceNotice, error)
	Create(ctx context.Context, input model.MaintenanceNoticeCreateInput) (model.MaintenanceNotice, error)
	Update(ctx context.Context, id int, input model.MaintenanceNoticeUpdateInput) (model.MaintenanceNotice, error)
	Delete(ctx context.Context, id int) error
}

type maintenanceNoticeRepository struct {
	notices *data.MaintenanceNoticeProvider
	ops     *operate.MaintenanceNoticeOperateProvider
}

// NewMaintenanceNoticeRepository 创建单产品维护通知仓储，所有跨表写事务均委托 operate 层完成。
func NewMaintenanceNoticeRepository(notices *data.MaintenanceNoticeProvider, ops *operate.MaintenanceNoticeOperateProvider) MaintenanceNoticeRepository {
	return &maintenanceNoticeRepository{notices: notices, ops: ops}
}

// List 按可选产品 ID、授权产品集合与状态分页查询维护通知。
func (r *maintenanceNoticeRepository) List(ctx context.Context, productID *int, allowedIDs []int, status *int, page model.Page) ([]model.MaintenanceNotice, int, error) {
	items, total, err := r.notices.ListByProductIDs(ctx, productID, allowedIDs, status, page.Offset(), page.PageSize)
	if err != nil {
		return nil, 0, mapInternalError(err)
	}
	result := make([]model.MaintenanceNotice, 0, len(items))
	for _, item := range items {
		result = append(result, toMaintenanceModel(item))
	}
	return result, total, nil
}

// GetByID 按主键查询单条维护通知。
func (r *maintenanceNoticeRepository) GetByID(ctx context.Context, id int) (model.MaintenanceNotice, error) {
	item, err := r.notices.GetByID(ctx, id)
	if err != nil {
		if ent.IsNotFound(err) {
			return model.MaintenanceNotice{}, model.NewError(model.ErrorNotFound, "MAINTENANCE_NOTICE_NOT_FOUND", "维护通知不存在")
		}
		return model.MaintenanceNotice{}, mapInternalError(err)
	}
	return toMaintenanceModel(item), nil
}

// Create 委托 operate 层在主库事务内创建维护通知，并转换领域错误。
func (r *maintenanceNoticeRepository) Create(ctx context.Context, input model.MaintenanceNoticeCreateInput) (model.MaintenanceNotice, error) {
	created, err := r.ops.Create(ctx, data.MaintenanceNoticeWriteInput{
		ProductID: input.ProductID,
		Title:     input.Title,
		Content:   input.Content,
		Status:    input.Status,
		StartAt:   input.StartAt,
		EndAt:     input.EndAt,
		UpdatedBy: input.UpdatedBy,
	})
	if err != nil {
		return model.MaintenanceNotice{}, mapMaintenanceError(err)
	}
	return toMaintenanceModel(created), nil
}

// Update 委托 operate 层在主库事务内更新维护通知，并转换领域错误。
func (r *maintenanceNoticeRepository) Update(ctx context.Context, id int, input model.MaintenanceNoticeUpdateInput) (model.MaintenanceNotice, error) {
	updated, err := r.ops.Update(ctx, id, data.MaintenanceNoticeWriteInput{
		Title:     input.Title,
		Content:   input.Content,
		Status:    input.Status,
		StartAt:   input.StartAt,
		EndAt:     input.EndAt,
		UpdatedBy: input.UpdatedBy,
	})
	if err != nil {
		return model.MaintenanceNotice{}, mapMaintenanceError(err)
	}
	return toMaintenanceModel(updated), nil
}

// Delete 委托 operate 层在主库事务内删除已关闭的维护通知，并转换保护错误。
func (r *maintenanceNoticeRepository) Delete(ctx context.Context, id int) error {
	return mapMaintenanceError(r.ops.Delete(ctx, id))
}

// mapMaintenanceError 将 operate 层维护通知哨兵错误映射为标准领域错误。
func mapMaintenanceError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, operate.ErrProductNotFound):
		return model.NewError(model.ErrorNotFound, "PRODUCT_NOT_FOUND", "指定产品不存在")
	case errors.Is(err, operate.ErrMaintenanceNoticeNotFound):
		return model.NewError(model.ErrorNotFound, "MAINTENANCE_NOTICE_NOT_FOUND", "维护通知不存在")
	case errors.Is(err, operate.ErrMaintenanceAlreadyActive):
		return model.NewError(model.ErrorConflict, "MAINTENANCE_ALREADY_ACTIVE", "该产品已有开启中的维护通知，请先关闭后再开启")
	case errors.Is(err, operate.ErrMaintenanceActiveProtected):
		return model.NewError(model.ErrorConflict, "MAINTENANCE_ACTIVE_PROTECTED", "开启中的维护通知不可直接删除，请先关闭")
	default:
		return mapInternalError(err)
	}
}

// toMaintenanceModel 将主库 Ent MaintenanceNotice 实体转换为领域模型。
func toMaintenanceModel(item *ent.MaintenanceNotice) model.MaintenanceNotice {
	return model.MaintenanceNotice{
		ID:        item.ID,
		ProductID: item.ProductID,
		Title:     item.Title,
		Content:   item.Content,
		Status:    item.Status,
		StartAt:   item.StartAt,
		EndAt:     item.EndAt,
		UpdatedBy: item.UpdatedBy,
		CreatedAt: item.CreatedAt,
		UpdatedAt: item.UpdatedAt,
	}
}
