package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/services/worker/consumer"
)

var (
	// ErrProvisionTargetNotFound 表示主库中不存在建库消息指向的产品。
	ErrProvisionTargetNotFound = errors.New("provision product not found")
	// ErrProvisionLockUnavailable 表示同一产品的建库分布式锁正被其他 Worker 持有。
	ErrProvisionLockUnavailable = errors.New("provision lock busy")
	// ErrProvisionDatabaseMissing 表示已建库成功过的产品在当前实例找不到库，禁止自动建空库。
	ErrProvisionDatabaseMissing = errors.New("provision database missing")
	// ErrProvisionInvalidTarget 表示产品标识或库名校验失败。
	ErrProvisionInvalidTarget = errors.New("provision invalid target")
)

// ProductProvisionState 描述建库处理器所需的主库产品状态快照。
type ProductProvisionState struct {
	ID             int
	ProductKey     string
	DBName         string
	Status         int
	SchemaVersion  string
	LastMigratedAt *time.Time
}

// ProductStateStore 定义建库处理器读写主库产品状态的窄接口，保持 handlers 零 Ent 依赖。
type ProductStateStore interface {
	GetProduct(ctx context.Context, productID int) (ProductProvisionState, error)
	MarkProvisioning(ctx context.Context, productID int) (bool, error)
	MarkReady(ctx context.Context, productID int, schemaVersion string, migratedAt time.Time) error
	MarkFailed(ctx context.Context, productID int, lastError string) error
}

// ProductProvisioner 定义建库互斥锁与受控建库/迁移执行器的窄接口。
type ProductProvisioner interface {
	WithLock(ctx context.Context, productKey string, fn func(context.Context) error) error
	Provision(ctx context.Context, productKey, dbName string, allowCreateDB bool) (string, error)
}

// ProductProvisionHandler 消费 platform.product.provision_requested，完成受控建库、公共表迁移与状态回写。
type ProductProvisionHandler struct {
	store       ProductStateStore
	provisioner ProductProvisioner
	logger      *slog.Logger
}

// NewProductProvisionHandler 创建产品异步建库事件处理器。
func NewProductProvisionHandler(store ProductStateStore, provisioner ProductProvisioner, logger *slog.Logger) *ProductProvisionHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &ProductProvisionHandler{store: store, provisioner: provisioner, logger: logger}
}

// EventType 返回该处理器绑定的平台事件类型。
func (h *ProductProvisionHandler) EventType() string {
	return messaging.EventProductProvisionRequested
}

// Handle 校验产品状态、加互斥锁执行受控建库与公共表结构迁移，并按可重试/永久失败分类返回结果。
func (h *ProductProvisionHandler) Handle(ctx context.Context, event messaging.Event) error {
	started := time.Now()
	var payload messaging.ProductProvisionPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil || payload.ProductID <= 0 || !conf.IsValidProductKey(payload.ProductKey) {
		return consumer.Permanent(fmt.Errorf("PROVISION_INVALID_TARGET: invalid provision payload"))
	}

	state, err := h.store.GetProduct(ctx, payload.ProductID)
	if err != nil {
		if errors.Is(err, ErrProvisionTargetNotFound) {
			return consumer.Permanent(fmt.Errorf("MSG_PRODUCT_NOT_FOUND: product %d not found", payload.ProductID))
		}
		return err
	}
	if state.ProductKey != payload.ProductKey || state.DBName != payload.DBName {
		_ = h.store.MarkFailed(ctx, state.ID, "PROVISION_INVALID_TARGET: payload mismatch with master record")
		return consumer.Permanent(fmt.Errorf("PROVISION_INVALID_TARGET: product %d key/db mismatch", state.ID))
	}
	if state.Status == sharedmodel.ProductStatusDisabled {
		return consumer.Permanent(fmt.Errorf("MSG_PRODUCT_DISABLED: product %d is disabled", state.ID))
	}
	if state.Status == sharedmodel.ProductStatusReady && payload.TargetSchemaVersion != "" && state.SchemaVersion >= payload.TargetSchemaVersion {
		return nil
	}

	err = h.provisioner.WithLock(ctx, state.ProductKey, func(lockCtx context.Context) error {
		return h.executeLockedProvision(lockCtx, state.ID, payload.TargetSchemaVersion, event.ID, started)
	})
	if errors.Is(err, ErrProvisionLockUnavailable) {
		return fmt.Errorf("PROVISION_LOCK_BUSY: %w", err)
	}
	return err
}

// executeLockedProvision 在持有建库互斥锁的前提下二次检查状态并执行建库、迁移与状态回写。
func (h *ProductProvisionHandler) executeLockedProvision(ctx context.Context, productID int, targetVersion, messageID string, started time.Time) error {
	lockedState, err := h.store.GetProduct(ctx, productID)
	if err != nil {
		return err
	}
	if lockedState.Status == sharedmodel.ProductStatusDisabled {
		return consumer.Permanent(fmt.Errorf("MSG_PRODUCT_DISABLED: product %d is disabled", lockedState.ID))
	}
	if lockedState.Status == sharedmodel.ProductStatusReady && targetVersion != "" && lockedState.SchemaVersion >= targetVersion {
		return nil
	}
	if _, err := h.store.MarkProvisioning(ctx, lockedState.ID); err != nil {
		return fmt.Errorf("PROVISION_STATE_UPDATE_FAILED: %w", err)
	}
	h.logger.Info("product.provision.started",
		"product_id", lockedState.ID,
		"product_key", lockedState.ProductKey,
		"db_name", lockedState.DBName,
		"message_id", messageID,
	)

	allowCreateDB := lockedState.LastMigratedAt == nil
	version, provErr := h.provisioner.Provision(ctx, lockedState.ProductKey, lockedState.DBName, allowCreateDB)
	if provErr != nil {
		if errors.Is(provErr, ErrProvisionDatabaseMissing) || errors.Is(provErr, ErrProvisionInvalidTarget) {
			_ = h.store.MarkFailed(ctx, lockedState.ID, "数据库不存在或目标不合法，请检查 overrides 配置")
			return consumer.Permanent(fmt.Errorf("PROVISION_INVALID_TARGET: %w", provErr))
		}
		_ = h.store.MarkFailed(ctx, lockedState.ID, provErr.Error())
		h.logger.Error("product.provision.failed",
			"product_id", lockedState.ID,
			"product_key", lockedState.ProductKey,
			"message_id", messageID,
			"code", "PROVISION_DDL_FAILED",
			"duration_ms", time.Since(started).Milliseconds(),
			"error", provErr,
		)
		return fmt.Errorf("PROVISION_DDL_FAILED: %w", provErr)
	}

	if err := h.store.MarkReady(ctx, lockedState.ID, version, time.Now()); err != nil {
		return fmt.Errorf("PROVISION_STATE_UPDATE_FAILED: %w", err)
	}
	h.logger.Info("product.provision.succeeded",
		"product_id", lockedState.ID,
		"product_key", lockedState.ProductKey,
		"db_name", lockedState.DBName,
		"schema_version", version,
		"message_id", messageID,
		"duration_ms", time.Since(started).Milliseconds(),
	)
	return nil
}
