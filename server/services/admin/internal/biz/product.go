package biz

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"project.com/conf"
	"project.com/pkg/messaging"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

const pendingReprovisionCooldown = 5 * time.Minute

// ProductEventPublisher 定义管理端业务层发布异步事件的窄接口，底层统一经 messaging.Publisher 落盘失败兜底 Outbox。
type ProductEventPublisher interface {
	Publish(ctx context.Context, event messaging.Event, queueMode, productKey string) error
}

// ProductCacheInvalidator 定义停用或变更产品时驱逐连接池与元数据缓存的窄接口。
type ProductCacheInvalidator interface {
	EvictProduct(productID int, productKey string)
}

// ProductUsecase 负责主库产品管理、建库事件投递、分布式锁防重与启停缓存驱逐业务。
type ProductUsecase struct {
	products    repository.ProductRepository
	cfg         *conf.Configs
	publisher   ProductEventPublisher
	invalidator ProductCacheInvalidator
	locker      *redisx.Locker
}

// NewProductUsecase 创建产品管理业务用例。
func NewProductUsecase(products repository.ProductRepository, cfg *conf.Configs, publisher ProductEventPublisher, invalidator ProductCacheInvalidator, locker *redisx.Locker) *ProductUsecase {
	return &ProductUsecase{
		products:    products,
		cfg:         cfg,
		publisher:   publisher,
		invalidator: invalidator,
		locker:      locker,
	}
}

// List 按可选整数状态与当前管理员产品数据范围分页查询产品列表。
func (u *ProductUsecase) List(ctx context.Context, status *int, page model.Page, operator model.Principal) ([]model.Product, int, error) {
	if status != nil && !model.IsValidProductStatus(*status) {
		return nil, 0, model.NewError(model.ErrorInvalid, "INVALID_STATUS", "产品状态筛选值无效")
	}
	return u.products.List(ctx, status, operator.AllowedProductIDSlice(), page.Normalize())
}

// ListOptions 返回当前管理员有权访问的已就绪产品精简列表，供后台产品切换器下拉使用。
func (u *ProductUsecase) ListOptions(ctx context.Context, operator model.Principal) ([]model.ProductOption, error) {
	return u.products.ListReady(ctx, operator.AllowedProductIDSlice())
}

// Get 查询单个产品详情及建库迁移状态，非全产品管理员越权返回 403 PRODUCT_FORBIDDEN。
func (u *ProductUsecase) Get(ctx context.Context, id int, operator model.Principal) (model.Product, error) {
	if id <= 0 {
		return model.Product{}, model.NewError(model.ErrorNotFound, "PRODUCT_NOT_FOUND", "指定产品不存在")
	}
	if !operator.CanAccessProduct(id) {
		return model.Product{}, model.NewError(model.ErrorForbidden, "PRODUCT_FORBIDDEN", "当前管理员无权访问该产品")
	}
	return u.products.GetByID(ctx, id)
}

// Create 校验产品标识与名称，写入主库 pending 状态并在提交后投递异步建库任务。
// 关键约束：若发布 RabbitMQ 失败，底层 Publisher 会自动转入主库 Outbox，不回滚已提交记录也不伪造接口失败。
func (u *ProductUsecase) Create(ctx context.Context, input model.ProductCreateInput, operator model.Principal, requestMeta model.RequestMeta) (model.Product, error) {
	key := strings.TrimSpace(input.ProductKey)
	name := strings.TrimSpace(input.Name)
	desc := strings.TrimSpace(input.Description)
	if !conf.IsValidProductKey(key) {
		return model.Product{}, model.NewError(model.ErrorInvalid, "PRODUCT_KEY_INVALID", "产品标识必须以小写字母开头，仅含小写字母、数字或下划线且长度 2~32 位")
	}
	if name == "" || len(name) > 100 {
		return model.Product{}, model.NewError(model.ErrorInvalid, "INVALID_PRODUCT", "产品名称不能为空且不超过 100 字符")
	}
	dbName, err := u.cfg.Data.Product.BuildProductDBName(key)
	if err != nil {
		return model.Product{}, model.NewError(model.ErrorInvalid, "PRODUCT_KEY_INVALID", "产品标识格式不合法")
	}
	var created model.Product
	err = u.withProductLock(ctx, rediskeys.LockProductCreate(key), "产品创建请求正在处理中，请勿重复提交", func(lockCtx context.Context) error {
		saved, createErr := u.products.Create(lockCtx, key, name, desc, dbName, messaging.QueueModeShared)
		if createErr != nil {
			return createErr
		}
		created = saved
		return nil
	})
	if err != nil {
		return model.Product{}, err
	}
	if u.invalidator != nil {
		u.invalidator.EvictProduct(created.ID, created.ProductKey)
	}
	u.publishProvision(ctx, created, "create", operator.AdminID, requestMeta.RequestID)
	return created, nil
}

// Update 更新产品名称、描述与启停状态；非全产品管理员越权返回 403 PRODUCT_FORBIDDEN。
func (u *ProductUsecase) Update(ctx context.Context, id int, input model.ProductUpdateInput, operator model.Principal) (model.Product, error) {
	if id <= 0 {
		return model.Product{}, model.NewError(model.ErrorNotFound, "PRODUCT_NOT_FOUND", "指定产品不存在")
	}
	if !operator.CanAccessProduct(id) {
		return model.Product{}, model.NewError(model.ErrorForbidden, "PRODUCT_FORBIDDEN", "当前管理员无权访问该产品")
	}
	name := strings.TrimSpace(input.Name)
	desc := strings.TrimSpace(input.Description)
	if name == "" || len(name) > 100 {
		return model.Product{}, model.NewError(model.ErrorInvalid, "INVALID_PRODUCT", "产品名称不能为空且不超过 100 字符")
	}
	if !model.IsValidProductUpdateStatus(input.Status) {
		return model.Product{}, model.NewError(model.ErrorInvalid, "INVALID_STATUS", "产品状态仅允许切换为 3(已就绪) 或 0(已停用)")
	}
	current, err := u.products.GetByID(ctx, id)
	if err != nil {
		return model.Product{}, err
	}
	if !model.IsValidProductUpdateStatus(current.Status) {
		return model.Product{}, model.NewError(model.ErrorConflict, "INVALID_STATUS", "尚未建库完成的产品不允许直接切换启停状态")
	}
	updated, err := u.products.UpdateMeta(ctx, id, name, desc, input.Status)
	if err != nil {
		return model.Product{}, err
	}
	if u.invalidator != nil {
		u.invalidator.EvictProduct(updated.ID, updated.ProductKey)
	}
	return updated, nil
}

// Provision 手动重新投递异步建库任务；非全产品管理员越权返回 403 PRODUCT_FORBIDDEN。
func (u *ProductUsecase) Provision(ctx context.Context, id int, operator model.Principal, requestMeta model.RequestMeta) (model.Product, error) {
	if id <= 0 {
		return model.Product{}, model.NewError(model.ErrorNotFound, "PRODUCT_NOT_FOUND", "指定产品不存在")
	}
	if !operator.CanAccessProduct(id) {
		return model.Product{}, model.NewError(model.ErrorForbidden, "PRODUCT_FORBIDDEN", "当前管理员无权访问该产品")
	}
	var updated model.Product
	err := u.withProductLock(ctx, rediskeys.LockProductProvisionTrigger(id), "该产品正在触发建库，请稍后刷新", func(lockCtx context.Context) error {
		current, getErr := u.products.GetByID(lockCtx, id)
		if getErr != nil {
			return getErr
		}
		allowed := current.Status == model.ProductStatusFailed
		if current.Status == model.ProductStatusPending {
			refTime := current.CreatedAt
			if current.LastRequestedAt != nil {
				refTime = *current.LastRequestedAt
			}
			allowed = time.Since(refTime) >= pendingReprovisionCooldown
		}
		if !allowed {
			return model.NewError(model.ErrorConflict, "PRODUCT_PROVISION_NOT_ALLOWED", "仅建库失败或待建库超过 5 分钟的产品允许手动重新建库")
		}
		saved, markErr := u.products.MarkRequested(lockCtx, id, time.Now())
		if markErr != nil {
			return markErr
		}
		updated = saved
		return nil
	})
	if err != nil {
		return model.Product{}, err
	}
	if u.invalidator != nil {
		u.invalidator.EvictProduct(updated.ID, updated.ProductKey)
	}
	u.publishProvision(ctx, updated, "retry", operator.AdminID, requestMeta.RequestID)
	return updated, nil
}

// withProductLock 为产品创建与手动重触发建库加短时分布式锁，防止并发重复操作。
func (u *ProductUsecase) withProductLock(ctx context.Context, lockKey, conflictMsg string, fn func(context.Context) error) error {
	if u.locker == nil {
		return fn(ctx)
	}
	err := u.locker.WithLock(ctx, lockKey, redisx.LockOptions{TTL: 10 * time.Second}, fn)
	if errors.Is(err, redisx.ErrLockNotAcquired) {
		return model.NewError(model.ErrorConflict, "OPERATION_IN_PROGRESS", conflictMsg)
	}
	return err
}

// publishProvision 构造并投递 platform.product.provision_requested 建库事件，失败时由 Publisher 自动写主库 Outbox。
func (u *ProductUsecase) publishProvision(ctx context.Context, item model.Product, trigger string, operatorID int, requestID string) {
	if u.publisher == nil {
		return
	}
	payload, err := json.Marshal(messaging.ProductProvisionPayload{
		ProductID:           item.ID,
		ProductKey:          item.ProductKey,
		DBName:              item.DBName,
		TargetSchemaVersion: messaging.ProductSchemaVersion,
		Trigger:             trigger,
		OperatorAdminID:     operatorID,
	})
	if err != nil {
		return
	}
	event := messaging.Event{
		ID:            uuid.NewString(),
		Type:          messaging.EventProductProvisionRequested,
		Version:       1,
		OccurredAt:    time.Now(),
		CorrelationID: requestID,
		Payload:       payload,
	}
	_ = u.publisher.Publish(ctx, event, "", "")
}
