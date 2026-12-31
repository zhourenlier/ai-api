package biz

import (
	"context"
	"errors"
	"strings"
	"time"

	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

// MaintenanceNoticeUsecase 负责主库单产品维护通知的查询、分布式锁互斥启停与缓存即时失效。
type MaintenanceNoticeUsecase struct {
	notices repository.MaintenanceNoticeRepository
	cache   *redisx.Cache
	locker  *redisx.Locker
}

// NewMaintenanceNoticeUsecase 创建带 Redis 缓存失效与分布式锁的单产品维护通知业务用例。
func NewMaintenanceNoticeUsecase(notices repository.MaintenanceNoticeRepository, cache *redisx.Cache, locker *redisx.Locker) *MaintenanceNoticeUsecase {
	return &MaintenanceNoticeUsecase{notices: notices, cache: cache, locker: locker}
}

// List 按可选产品 ID、状态与当前管理员产品数据范围分页查询维护通知列表。
func (u *MaintenanceNoticeUsecase) List(ctx context.Context, productID *int, status *int, page model.Page, operator model.Principal) ([]model.MaintenanceNotice, int, error) {
	if status != nil && !model.IsValidMaintenanceStatus(*status) {
		return nil, 0, model.NewError(model.ErrorInvalid, "INVALID_MAINTENANCE_NOTICE", "维护通知状态必须为 0(关闭) 或 1(开启)")
	}
	if productID != nil && *productID > 0 && !operator.CanAccessProduct(*productID) {
		return nil, 0, model.NewError(model.ErrorForbidden, "PRODUCT_FORBIDDEN", "当前管理员无权访问该产品")
	}
	return u.notices.List(ctx, productID, operator.AllowedProductIDSlice(), status, page.Normalize())
}

// Create 校验参数、产品数据范围与时间范围后新增单产品维护通知，同产品唯一开启约束由仓储事务保证。
func (u *MaintenanceNoticeUsecase) Create(ctx context.Context, input model.MaintenanceNoticeCreateInput, operator model.Principal) (model.MaintenanceNotice, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Content = strings.TrimSpace(input.Content)
	if input.ProductID <= 0 || input.Title == "" || input.Content == "" {
		return model.MaintenanceNotice{}, model.NewError(model.ErrorInvalid, "INVALID_MAINTENANCE_NOTICE", "产品 ID、维护标题和公告内容不能为空")
	}
	if !operator.CanAccessProduct(input.ProductID) {
		return model.MaintenanceNotice{}, model.NewError(model.ErrorForbidden, "PRODUCT_FORBIDDEN", "当前管理员无权操作该产品的维护通知")
	}
	if !model.IsValidMaintenanceStatus(input.Status) {
		return model.MaintenanceNotice{}, model.NewError(model.ErrorInvalid, "INVALID_MAINTENANCE_NOTICE", "维护通知状态必须为 0(关闭) 或 1(开启)")
	}
	if input.StartAt != nil && input.EndAt != nil && input.EndAt.Before(*input.StartAt) {
		return model.MaintenanceNotice{}, model.NewError(model.ErrorInvalid, "INVALID_MAINTENANCE_NOTICE", "维护结束时间不得早于开始时间")
	}
	adminID := operator.AdminID
	input.UpdatedBy = &adminID
	var created model.MaintenanceNotice
	err := u.withProductMaintenanceLock(ctx, input.ProductID, func(lockCtx context.Context) error {
		saved, createErr := u.notices.Create(lockCtx, input)
		if createErr != nil {
			return createErr
		}
		created = saved
		return nil
	})
	if err != nil {
		return model.MaintenanceNotice{}, err
	}
	u.invalidateMaintenanceCache(ctx, created.ProductID)
	return created, nil
}

// Update 校验参数后在单产品分布式锁保护下更新维护通知，并立即失效该产品维护状态缓存。
func (u *MaintenanceNoticeUsecase) Update(ctx context.Context, id int, input model.MaintenanceNoticeUpdateInput, operator model.Principal) (model.MaintenanceNotice, error) {
	if id <= 0 {
		return model.MaintenanceNotice{}, model.NewError(model.ErrorNotFound, "MAINTENANCE_NOTICE_NOT_FOUND", "维护通知不存在")
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Content = strings.TrimSpace(input.Content)
	if input.Title == "" || input.Content == "" {
		return model.MaintenanceNotice{}, model.NewError(model.ErrorInvalid, "INVALID_MAINTENANCE_NOTICE", "维护标题和公告内容不能为空")
	}
	if !model.IsValidMaintenanceStatus(input.Status) {
		return model.MaintenanceNotice{}, model.NewError(model.ErrorInvalid, "INVALID_MAINTENANCE_NOTICE", "维护通知状态必须为 0(关闭) 或 1(开启)")
	}
	if input.StartAt != nil && input.EndAt != nil && input.EndAt.Before(*input.StartAt) {
		return model.MaintenanceNotice{}, model.NewError(model.ErrorInvalid, "INVALID_MAINTENANCE_NOTICE", "维护结束时间不得早于开始时间")
	}
	current, err := u.notices.GetByID(ctx, id)
	if err != nil {
		return model.MaintenanceNotice{}, err
	}
	if !operator.CanAccessProduct(current.ProductID) {
		return model.MaintenanceNotice{}, model.NewError(model.ErrorForbidden, "PRODUCT_FORBIDDEN", "当前管理员无权操作该产品的维护通知")
	}
	adminID := operator.AdminID
	input.UpdatedBy = &adminID
	var updated model.MaintenanceNotice
	err = u.withProductMaintenanceLock(ctx, current.ProductID, func(lockCtx context.Context) error {
		saved, updateErr := u.notices.Update(lockCtx, id, input)
		if updateErr != nil {
			return updateErr
		}
		updated = saved
		return nil
	})
	if err != nil {
		return model.MaintenanceNotice{}, err
	}
	u.invalidateMaintenanceCache(ctx, updated.ProductID)
	return updated, nil
}

// Delete 删除已关闭的维护通知并在成功后清理对应产品的维护状态缓存。
func (u *MaintenanceNoticeUsecase) Delete(ctx context.Context, id int, operator model.Principal) error {
	if id <= 0 {
		return model.NewError(model.ErrorNotFound, "MAINTENANCE_NOTICE_NOT_FOUND", "维护通知不存在")
	}
	current, err := u.notices.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if !operator.CanAccessProduct(current.ProductID) {
		return model.NewError(model.ErrorForbidden, "PRODUCT_FORBIDDEN", "当前管理员无权操作该产品的维护通知")
	}
	err = u.withProductMaintenanceLock(ctx, current.ProductID, func(lockCtx context.Context) error {
		return u.notices.Delete(lockCtx, id)
	})
	if err != nil {
		return err
	}
	u.invalidateMaintenanceCache(ctx, current.ProductID)
	return nil
}

// withProductMaintenanceLock 按整数产品 ID 加分布式锁，与数据库事务共同保障单产品唯一开启维护通知。
func (u *MaintenanceNoticeUsecase) withProductMaintenanceLock(ctx context.Context, productID int, fn func(context.Context) error) error {
	if u.locker == nil {
		return fn(ctx)
	}
	err := u.locker.WithLock(ctx, rediskeys.LockMaintenanceProduct(productID), redisx.LockOptions{
		TTL:         10 * time.Second,
		WaitTimeout: 2 * time.Second,
	}, fn)
	if errors.Is(err, redisx.ErrLockNotAcquired) {
		return model.NewError(model.ErrorConflict, "OPERATION_IN_PROGRESS", "该产品维护通知正在变更中，请稍后重试")
	}
	return err
}

// invalidateMaintenanceCache 删除单产品维护状态 Redis 缓存，确保维护开关跨实例即时生效。
func (u *MaintenanceNoticeUsecase) invalidateMaintenanceCache(ctx context.Context, productID int) {
	if u.cache != nil && productID > 0 {
		_ = u.cache.Delete(ctx, rediskeys.ActiveMaintenance(productID))
	}
}
