package worker

import (
	"context"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
)

const (
	orderReconcileInterval     = 60 * time.Second
	orderFulfillGraceWindow    = 2 * time.Minute
	orderCallbackPendingGrace  = 1 * time.Minute
	orderReconcileBatchPerProd = 50
)

// orderReconciler 定期扫描全部就绪产品子库，自动自愈极端崩溃导致的滞留待履约订单，并在未启用 RabbitMQ 延迟插件时兜底补发到期外部回调。
type orderReconciler struct {
	products  *defaultdata.ProductProvider
	manager   *productdata.ProductDBManager
	publisher *messaging.Publisher
	interval  time.Duration
	logger    *slog.Logger
}

// newOrderReconciler 创建订单履约与外部回调自动自愈巡检器。
func newOrderReconciler(
	products *defaultdata.ProductProvider,
	manager *productdata.ProductDBManager,
	publisher *messaging.Publisher,
	logger *slog.Logger,
) *orderReconciler {
	if logger == nil {
		logger = slog.Default()
	}
	return &orderReconciler{
		products:  products,
		manager:   manager,
		publisher: publisher,
		interval:  orderReconcileInterval,
		logger:    logger,
	}
}

// Run 按固定周期执行滞留履约单与到期回调任务的扫描补发，响应 ctx 取消后立即释放定时器退出。
func (r *orderReconciler) Run(ctx context.Context) error {
	if r == nil || r.products == nil || r.manager == nil || r.publisher == nil {
		return nil
	}
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			r.reconcileOnce(ctx)
		}
	}
}

// reconcileOnce 串行遍历全部就绪产品子库，分别补发滞留待履约单与到期外部回调任务。
func (r *orderReconciler) reconcileOnce(ctx context.Context) {
	items, err := r.products.ListMigrated(ctx)
	if err != nil {
		r.logger.Warn("order reconciler list migrated products failed", "error", err)
		return
	}
	now := time.Now().UTC()
	for _, prod := range items {
		if ctx.Err() != nil {
			return
		}
		if prod.Status != sharedmodel.ProductStatusReady {
			continue
		}
		db, openErr := r.manager.Get(ctx, prod.ID)
		if openErr != nil {
			continue
		}
		r.reconcileStuckFulfillments(ctx, prod.ID, prod.ProductKey, prod.QueueMode, db, now)
		r.reconcileDueCallbacks(ctx, prod.ID, prod.ProductKey, prod.QueueMode, db, now)
	}
}

// reconcileStuckFulfillments 扫描并重推已支付超过宽限期仍处于待履约态的正式订单。
func (r *orderReconciler) reconcileStuckFulfillments(
	ctx context.Context,
	productID int,
	productKey, queueMode string,
	db *productdata.ProductData,
	now time.Time,
) {
	rows, err := db.Orders().ListStuckPendingFulfill(ctx, now.Add(-orderFulfillGraceWindow), orderReconcileBatchPerProd)
	if err != nil || len(rows) == 0 {
		return
	}
	for _, ord := range rows {
		extra, _ := db.OrderExtras().GetByOrderID(ctx, ord.ID)
		sourceID, deviceCode, deviceOS := 0, "", 0
		if extra != nil {
			sourceID = extra.SourceID
			deviceCode = extra.DeviceCode
			deviceOS = extra.DeviceOs
		}
		evt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderPaid, productID, "reconciler", messaging.ProductOrderPaidPayload{
			OrderID:    ord.ID,
			OrderNo:    ord.OrderNo,
			UserID:     ord.UserID,
			PlanID:     ord.PlanID,
			PlanType:   ord.PlanType,
			SourceID:   sourceID,
			PaidCents:  ord.PaidCents,
			DeviceCode: deviceCode,
			DeviceOS:   deviceOS,
		})
		if evtErr != nil {
			continue
		}
		if pubErr := r.publisher.Publish(ctx, evt, queueMode, productKey); pubErr != nil {
			r.logger.Warn("order reconciler republish stuck paid order failed",
				"product_id", productID, "order_no", ord.OrderNo, "error", pubErr)
		}
	}
}

// reconcileDueCallbacks 扫描已到重试时间或长时间未发出的外部回调任务并重新入队，兜底无延迟插件场景。
func (r *orderReconciler) reconcileDueCallbacks(
	ctx context.Context,
	productID int,
	productKey, queueMode string,
	db *productdata.ProductData,
	now time.Time,
) {
	rows, err := db.OrderCallbacks().ListDueCallbacks(ctx, now, now.Add(-orderCallbackPendingGrace), orderReconcileBatchPerProd)
	if err != nil || len(rows) == 0 {
		return
	}
	for _, cb := range rows {
		evt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderCallbackRequested, productID, "reconciler", messaging.ProductOrderCallbackPayload{
			CallbackID: cb.ID,
			OrderNo:    cb.OrderNo,
			EventType:  cb.EventType,
		})
		if evtErr != nil {
			continue
		}
		if pubErr := r.publisher.Publish(ctx, evt, queueMode, productKey); pubErr != nil {
			r.logger.Warn("order reconciler dispatch due callback failed",
				"product_id", productID, "callback_id", cb.ID, "order_no", cb.OrderNo, "error", pubErr)
		}
	}
}
