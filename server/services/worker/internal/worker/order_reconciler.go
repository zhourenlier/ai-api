package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	"project.com/pkg/messaging"
	"project.com/pkg/paygateway"
)

const (
	orderReconcileInterval     = 60 * time.Second
	orderFulfillGraceWindow    = 2 * time.Minute
	orderCallbackPendingGrace  = 1 * time.Minute
	orderRefundPollGrace       = 1 * time.Minute
	orderRefundPollMaxAge      = 7 * 24 * time.Hour
	orderReconcileBatchPerProd = 50
)

// orderReconcilerInput 封装订单自愈巡检器构造所需全部依赖。
type orderReconcilerInput struct {
	Products        *defaultdata.ProductProvider
	PaymentAccounts *defaultdata.PaymentAccountProvider
	Manager         *productdata.ProductDBManager
	Publisher       *messaging.Publisher
	Gateways        *paygateway.Registry
	Cipher          *paygateway.SecretCipher
	Logger          *slog.Logger
}

// orderReconciler 定期扫描全部就绪产品子库，自动自愈滞留待履约订单、到期外部回调与三方退款中订单。
type orderReconciler struct {
	products        *defaultdata.ProductProvider
	paymentAccounts *defaultdata.PaymentAccountProvider
	manager         *productdata.ProductDBManager
	publisher       *messaging.Publisher
	gateways        *paygateway.Registry
	cipher          *paygateway.SecretCipher
	interval        time.Duration
	logger          *slog.Logger
}

// newOrderReconciler 创建订单履约、外部回调与三方退款自动自愈巡检器。
func newOrderReconciler(input orderReconcilerInput) *orderReconciler {
	logger := input.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &orderReconciler{
		products:        input.Products,
		paymentAccounts: input.PaymentAccounts,
		manager:         input.Manager,
		publisher:       input.Publisher,
		gateways:        input.Gateways,
		cipher:          input.Cipher,
		interval:        orderReconcileInterval,
		logger:          logger,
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
	now := time.Now().UTC()
	if _, err := forEachReadyProductDB(ctx, r.products, r.manager, r.logger, "", func(prodCtx context.Context, prod readyProductItem) (int64, error) {
		r.reconcileStuckFulfillments(prodCtx, prod.ID, prod.ProductKey, prod.QueueMode, prod.DB, now)
		r.reconcileDueCallbacks(prodCtx, prod.ID, prod.ProductKey, prod.QueueMode, prod.DB, now)
		r.reconcileProcessingRefunds(prodCtx, prod.ID, prod.ProductKey, prod.QueueMode, prod.DB, now)
		r.reconcileStuckPointOps(prodCtx, prod.ID, prod.ProductKey, prod.QueueMode, prod.DB, now)
		return 0, nil
	}); err != nil && ctx.Err() == nil {
		r.logger.Warn("order reconciler list migrated products failed", "error", err)
	}
}

// reconcileStuckPointOps 扫描并补发滞留超过 1 分钟仍处于处理中的积分操作单，防止极端投递异常导致在途额度长期占用。
func (r *orderReconciler) reconcileStuckPointOps(
	ctx context.Context,
	productID int,
	productKey, queueMode string,
	db *productdata.ProductData,
	now time.Time,
) {
	rows, err := db.UserPointOps().ListStuckPending(ctx, now.Add(-orderCallbackPendingGrace), orderReconcileBatchPerProd)
	if err != nil || len(rows) == 0 {
		return
	}
	for _, op := range rows {
		evt, evtErr := messaging.NewProductEvent(messaging.EventPointsOperationRequested, productID, "reconciler", messaging.PointsOperationPayload{
			OpID:           op.ID,
			OpNo:           op.OpNo,
			UserID:         op.UserID,
			OpType:         op.OpType,
			IdempotencyKey: op.IdempotencyKey,
		})
		if evtErr != nil {
			continue
		}
		if pubErr := r.publisher.Publish(ctx, evt, queueMode, productKey); pubErr != nil {
			r.logger.Warn("reconciler republish stuck point op failed", "product_id", productID, "op_no", op.OpNo, "error", pubErr)
		}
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

// reconcileProcessingRefunds 轮询 7 天窗口内三方渠道处理中（status=1）的退款单：确认成功则幂等完结并投递事件，确认失败则原子回滚允许重退。
func (r *orderReconciler) reconcileProcessingRefunds(
	ctx context.Context,
	productID int,
	productKey, queueMode string,
	db *productdata.ProductData,
	now time.Time,
) {
	if r.gateways == nil || r.paymentAccounts == nil || r.cipher == nil {
		return
	}
	rows, err := db.OrderRefunds().ListProcessingBetween(ctx, now.Add(-orderRefundPollMaxAge), now.Add(-orderRefundPollGrace), orderReconcileBatchPerProd)
	if err != nil || len(rows) == 0 {
		return
	}
	for _, rf := range rows {
		if rf.PayAccountID <= 0 {
			continue
		}
		gw, gwErr := r.gateways.Get(rf.PayChannel)
		if gwErr != nil {
			continue
		}
		acc, accErr := r.paymentAccounts.GetByID(ctx, rf.PayAccountID)
		if accErr != nil {
			continue
		}
		creds, decErr := r.cipher.DecryptAccountCredentials(paygateway.DecryptAccountInput{
			AccountID: acc.ID,
			Code:      acc.Code,
			Provider:  acc.Provider,
			MchID:     acc.MchID,
			AppID:     acc.AppID,
			SignMode:  acc.SignMode,
			IsSandbox: acc.IsSandbox,
			Config:    acc.Config,
			UpdatedAt: acc.UpdatedAt,
		})
		if decErr != nil {
			continue
		}
		ev, qErr := gw.QueryRefund(ctx, paygateway.QueryRefundRequest{
			RefundNo:    rf.RefundNo,
			OrderNo:     rf.OrderNo,
			Credentials: creds,
		})
		if errors.Is(qErr, paygateway.ErrRefundFailed) || ev.Failed {
			if rbErr := db.WithTx(ctx, func(tx *productdata.ProductData) error {
				if _, err := tx.Orders().RollbackRefundingToPaid(ctx, rf.OrderID, now); err != nil {
					return err
				}
				_, err := tx.OrderRefunds().MarkFailed(ctx, rf.RefundNo, ev.FailReason, now)
				return err
			}); rbErr != nil {
				r.logger.Warn("order reconciler rollback failed refund error",
					"product_id", productID, "order_no", rf.OrderNo, "refund_no", rf.RefundNo, "error", rbErr)
			}
			continue
		}
		if qErr != nil {
			continue
		}
		var affected int
		if txErr := db.WithTx(ctx, func(tx *productdata.ProductData) error {
			var markErr error
			affected, markErr = tx.Orders().MarkRefunded(ctx, rf.OrderID, rf.RefundCents, now)
			if markErr != nil {
				return markErr
			}
			return tx.OrderRefunds().UpdateChannelResult(ctx, rf.RefundNo, ev.ChannelRefundNo, ev.RawPayload, now)
		}); txErr != nil || affected == 0 {
			continue
		}
		evt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderRefunded, productID, "reconciler", messaging.ProductOrderRefundedPayload{
			RefundNo:        rf.RefundNo,
			OrderID:         rf.OrderID,
			OrderNo:         rf.OrderNo,
			UserID:          rf.UserID,
			UserCouponID:    rf.UserCouponID,
			RefundCents:     rf.RefundCents,
			OperatorAdminID: rf.OperatorAdminID,
			Reason:          rf.Reason,
		})
		if evtErr == nil {
			_ = r.publisher.Publish(ctx, evt, queueMode, productKey)
		}
	}
}
