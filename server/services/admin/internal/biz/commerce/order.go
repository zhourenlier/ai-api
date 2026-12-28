package commerce

import (
	"context"
	"log/slog"
	"strings"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/pkg/paygateway"
	commercerepo "project.com/services/admin/internal/repository/commerce"
	"project.com/services/admin/model"
)

// OrderUsecase 承载管理端订单查询、统一退款确认（投递异步回收与退券队列）、全局回调设置与回调重推业务逻辑。
type OrderUsecase struct {
	orders    commercerepo.OrderRepository
	gateways  *paygateway.Registry
	publisher EventPublisher
	logger    *slog.Logger
}

// NewOrderUsecase 创建管理端订单与退款回调业务用例。
func NewOrderUsecase(orders commercerepo.OrderRepository, gateways *paygateway.Registry, publisher EventPublisher, logger *slog.Logger) *OrderUsecase {
	return &OrderUsecase{orders: orders, gateways: gateways, publisher: publisher, logger: logger}
}

// ListOrders 分页查询指定产品下的正式订单列表。
func (u *OrderUsecase) ListOrders(ctx context.Context, productID int, filter model.AdminOrderListFilter, page model.Page) ([]model.AdminOrder, int, error) {
	return u.orders.ListOrders(ctx, productID, filter, page.Normalize())
}

// GetOrderDetail 查询单笔正式订单完整详情（含 1:1 归因冷数据与支付原始报文）。
func (u *OrderUsecase) GetOrderDetail(ctx context.Context, productID, orderID int) (model.AdminOrder, error) {
	if orderID <= 0 {
		return model.AdminOrder{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "订单 ID 必须为正整数")
	}
	return u.orders.GetOrderDetail(ctx, productID, orderID)
}

// ListTempOrders 分页查询指定产品下的未支付临时订单列表。
func (u *OrderUsecase) ListTempOrders(ctx context.Context, productID int, filter model.AdminTempOrderListFilter, page model.Page) ([]model.AdminTempOrder, int, error) {
	return u.orders.ListTempOrders(ctx, productID, filter, page.Normalize())
}

// RefundOrder 通过统一退款入口完成退款落单并立即投递 product.order.refunded 异步事件（由队列回收会员权益、原路退回优惠券与推送退款回调）。
func (u *OrderUsecase) RefundOrder(ctx context.Context, input model.AdminOrderRefundInput) (model.AdminOrderRefund, error) {
	if input.OrderID <= 0 {
		return model.AdminOrderRefund{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "订单 ID 必须为正整数")
	}
	reason := strings.TrimSpace(input.Reason)
	if len([]rune(reason)) > 255 {
		return model.AdminOrderRefund{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "退款原因不能超过 255 个字符")
	}
	now := time.Now().UTC()
	refundNo := sharedmodel.GenerateRefundNo(now)
	refund, err := u.orders.ConfirmOrderRefund(ctx, commercerepo.ConfirmOrderRefundInput{
		ProductID:       input.ProductID,
		OrderID:         input.OrderID,
		OperatorAdminID: input.OperatorAdminID,
		RefundNo:        refundNo,
		Reason:          reason,
		Now:             now,
	})
	if err != nil {
		return model.AdminOrderRefund{}, err
	}
	if u.gateways != nil {
		if gw, gwErr := u.gateways.Get(refund.PayChannel); gwErr == nil {
			if _, refErr := gw.InitiateRefund(ctx, paygateway.RefundRequest{
				RefundNo:    refund.RefundNo,
				OrderNo:     refund.OrderNo,
				RefundCents: refund.RefundCents,
				Reason:      reason,
			}); refErr != nil && u.logger != nil {
				u.logger.Warn("paygateway initiate refund returned warning",
					"product_id", input.ProductID, "order_no", refund.OrderNo, "channel", refund.PayChannel, "error", refErr)
			}
		}
	}
	if u.publisher != nil {
		evt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderRefunded, input.ProductID, input.RequestID, messaging.ProductOrderRefundedPayload{
			RefundNo:        refund.RefundNo,
			OrderID:         refund.OrderID,
			OrderNo:         refund.OrderNo,
			UserID:          refund.UserID,
			UserCouponID:    refund.UserCouponID,
			RefundCents:     refund.RefundCents,
			OperatorAdminID: input.OperatorAdminID,
			Reason:          reason,
		})
		if evtErr == nil {
			pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			if pubErr := u.publisher.Publish(pubCtx, evt, input.QueueMode, input.ProductKey); pubErr != nil && u.logger != nil {
				u.logger.Warn("publish product.order.refunded failed (outbox fallback handles retry)",
					"product_id", input.ProductID, "order_no", refund.OrderNo, "refund_no", refund.RefundNo, "error", pubErr)
			}
		}
	}
	return refund, nil
}

// RetryFulfill 对极端崩溃导致的滞留待履约或履约失败正式订单，重新投递 product.order.paid 异步履约事件。
func (u *OrderUsecase) RetryFulfill(ctx context.Context, productID int, productKey, queueMode string, orderID int, requestID string) (model.AdminOrder, error) {
	if orderID <= 0 {
		return model.AdminOrder{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "订单 ID 必须为正整数")
	}
	ord, err := u.orders.GetOrderDetail(ctx, productID, orderID)
	if err != nil {
		return model.AdminOrder{}, err
	}
	if ord.PayStatus != sharedmodel.OrderPayStatusPaid {
		return model.AdminOrder{}, model.NewError(model.ErrorConflict, "ORDER_NOT_PAID", "仅已支付未退款的订单允许重新触发履约")
	}
	if ord.FulfillStatus == sharedmodel.OrderFulfillStatusFulfilled || ord.FulfillStatus == sharedmodel.OrderFulfillStatusRevoked {
		return model.AdminOrder{}, model.NewError(model.ErrorConflict, "ORDER_ALREADY_FULFILLED", "该订单已完成履约或已回收，无需重复补发")
	}
	if u.publisher != nil {
		sourceID := 0
		deviceCode := ""
		deviceOS := 0
		if ord.Extra != nil {
			sourceID = ord.Extra.SourceID
			deviceCode = ord.Extra.DeviceCode
			deviceOS = ord.Extra.DeviceOS
		}
		evt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderPaid, productID, requestID, messaging.ProductOrderPaidPayload{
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
		if evtErr == nil {
			pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			if pubErr := u.publisher.Publish(pubCtx, evt, queueMode, productKey); pubErr != nil && u.logger != nil {
				u.logger.Warn("republish product.order.paid failed (outbox fallback handles retry)",
					"product_id", productID, "order_no", ord.OrderNo, "error", pubErr)
			}
		}
	}
	return ord, nil
}

// ListRefunds 分页查询指定产品下的订单退款记录列表。
func (u *OrderUsecase) ListRefunds(ctx context.Context, productID int, filter model.AdminOrderRefundListFilter, page model.Page) ([]model.AdminOrderRefund, int, error) {
	return u.orders.ListRefunds(ctx, productID, filter, page.Normalize())
}

// GetPaymentCallbackSetting 读取当前产品全局统一的支付/退款回调设置。
func (u *OrderUsecase) GetPaymentCallbackSetting(ctx context.Context, productID int) (sharedmodel.PaymentCallbackSetting, error) {
	return u.orders.GetPaymentCallbackSetting(ctx, productID)
}

// SavePaymentCallbackSetting 校验并保存当前产品全局统一的支付/退款回调地址与签名密钥（留空或掩码值保留原有密钥）。
func (u *OrderUsecase) SavePaymentCallbackSetting(ctx context.Context, productID int, setting sharedmodel.PaymentCallbackSetting, operatorAdminID int) (sharedmodel.PaymentCallbackSetting, error) {
	setting = sharedmodel.NormalizePaymentCallbackSetting(setting)
	if setting.SignSecret == "" || sharedmodel.IsMaskedSignSecret(setting.SignSecret) {
		if existing, getErr := u.orders.GetPaymentCallbackSetting(ctx, productID); getErr == nil {
			setting.SignSecret = existing.SignSecret
		}
	}
	if msg := sharedmodel.ValidatePaymentCallbackSetting(setting); msg != "" {
		return sharedmodel.PaymentCallbackSetting{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", msg)
	}
	return u.orders.SavePaymentCallbackSetting(ctx, productID, setting, operatorAdminID)
}

// ListCallbacks 分页查询订单支付/退款外部回调通知任务列表。
func (u *OrderUsecase) ListCallbacks(ctx context.Context, productID int, filter model.AdminOrderCallbackListFilter, page model.Page) ([]model.AdminOrderCallback, int, error) {
	return u.orders.ListCallbacks(ctx, productID, filter, page.Normalize())
}

// RetryCallback 将指定回调任务重置为待发送状态并投递至回调队列立即重新推送。
func (u *OrderUsecase) RetryCallback(ctx context.Context, productID int, productKey, queueMode string, callbackID int, requestID string) (model.AdminOrderCallback, error) {
	if callbackID <= 0 {
		return model.AdminOrderCallback{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "回调任务 ID 必须为正整数")
	}
	updated, err := u.orders.ResetCallbackForRetry(ctx, productID, callbackID, time.Now().UTC())
	if err != nil {
		return model.AdminOrderCallback{}, err
	}
	if u.publisher != nil {
		evt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderCallbackRequested, productID, requestID, messaging.ProductOrderCallbackPayload{
			CallbackID: updated.ID,
			OrderNo:    updated.OrderNo,
			EventType:  updated.EventType,
		})
		if evtErr == nil {
			pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			if pubErr := u.publisher.Publish(pubCtx, evt, queueMode, productKey); pubErr != nil && u.logger != nil {
				u.logger.Warn("publish product.order.callback_requested failed",
					"product_id", productID, "callback_id", updated.ID, "error", pubErr)
			}
		}
	}
	return updated, nil
}
