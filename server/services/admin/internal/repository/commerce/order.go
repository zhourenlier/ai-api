package commerce

import (
	"context"
	"errors"
	"time"

	productdata "project.com/data/product"
	productent "project.com/data/product/ent"
	orderdata "project.com/data/product/order"
	sharedmodel "project.com/model"
	"project.com/services/admin/model"
)

// ConfirmOrderRefundInput 描述仓储层执行退款确认短事务的聚合入参。
type ConfirmOrderRefundInput struct {
	ProductID       int
	OrderID         int
	OperatorAdminID int
	RefundNo        string
	Reason          string
	Now             time.Time
}

// OrderRepository 定义管理端订单查询、统一退款确认、全局支付/退款回调设置及回调通知监控重推的仓储接口。
type OrderRepository interface {
	ListOrders(ctx context.Context, productID int, filter model.AdminOrderListFilter, page model.Page) ([]model.AdminOrder, int, error)
	GetOrderDetail(ctx context.Context, productID, orderID int) (model.AdminOrder, error)
	ListTempOrders(ctx context.Context, productID int, filter model.AdminTempOrderListFilter, page model.Page) ([]model.AdminTempOrder, int, error)
	ConfirmOrderRefund(ctx context.Context, input ConfirmOrderRefundInput) (model.AdminOrderRefund, error)
	ListRefunds(ctx context.Context, productID int, filter model.AdminOrderRefundListFilter, page model.Page) ([]model.AdminOrderRefund, int, error)
	GetPaymentCallbackSetting(ctx context.Context, productID int) (sharedmodel.PaymentCallbackSetting, error)
	SavePaymentCallbackSetting(ctx context.Context, productID int, setting sharedmodel.PaymentCallbackSetting, operatorAdminID int) (sharedmodel.PaymentCallbackSetting, error)
	ListCallbacks(ctx context.Context, productID int, filter model.AdminOrderCallbackListFilter, page model.Page) ([]model.AdminOrderCallback, int, error)
	ResetCallbackForRetry(ctx context.Context, productID, callbackID int, now time.Time) (model.AdminOrderCallback, error)
}

type orderRepository struct {
	manager *productdata.ProductDBManager
}

// NewOrderRepository 创建经 ProductDBManager 路由的多产品订单与回调仓储实现。
func NewOrderRepository(manager *productdata.ProductDBManager) OrderRepository {
	return &orderRepository{manager: manager}
}

// ListOrders 分页查询指定产品子库中的正式订单列表（纯单表 0 JOIN）。
func (r *orderRepository) ListOrders(ctx context.Context, productID int, filter model.AdminOrderListFilter, page model.Page) ([]model.AdminOrder, int, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := db.Orders().List(ctx, orderdata.OrderListFilter{
		UserID:        filter.UserID,
		OrderNo:       filter.OrderNo,
		BizOrderNo:    filter.BizOrderNo,
		PlanID:        filter.PlanID,
		PayStatus:     filter.PayStatus,
		FulfillStatus: filter.FulfillStatus,
		PayChannel:    filter.PayChannel,
		Offset:        page.Offset(),
		Limit:         page.PageSize,
	})
	if err != nil {
		return nil, 0, mapAdminOrderError(err)
	}
	items := make([]model.AdminOrder, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAdminOrderModel(row, nil))
	}
	return items, total, nil
}

// GetOrderDetail 按正式订单 ID 查询完整订单详情并按需加载 1:1 绑定的 order_extras 归因与原始报文。
func (r *orderRepository) GetOrderDetail(ctx context.Context, productID, orderID int) (model.AdminOrder, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.AdminOrder{}, err
	}
	row, err := db.Orders().GetByID(ctx, orderID)
	if err != nil {
		return model.AdminOrder{}, mapAdminOrderError(err)
	}
	extra, _ := db.OrderExtras().GetByOrderID(ctx, row.ID)
	return toAdminOrderModel(row, extra), nil
}

// ListTempOrders 分页查询指定产品子库中的未支付临时订单列表。
func (r *orderRepository) ListTempOrders(ctx context.Context, productID int, filter model.AdminTempOrderListFilter, page model.Page) ([]model.AdminTempOrder, int, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := db.TempOrders().List(ctx, orderdata.TempOrderListFilter{
		UserID:  filter.UserID,
		OrderNo: filter.OrderNo,
		PlanID:  filter.PlanID,
		Offset:  page.Offset(),
		Limit:   page.PageSize,
	})
	if err != nil {
		return nil, 0, mapAdminOrderError(err)
	}
	items := make([]model.AdminTempOrder, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.AdminTempOrder{
			ID:               row.ID,
			OrderNo:          row.OrderNo,
			BizOrderNo:       row.BizOrderNo,
			SourceClient:     row.SourceClient,
			UserID:           row.UserID,
			PlanID:           row.PlanID,
			PlanType:         row.PlanType,
			PlanName:         row.PlanName,
			Currency:         row.Currency,
			IsCustomPrice:    row.IsCustomPrice,
			PlanPriceCents:   row.PlanPriceCents,
			OrderAmountCents: row.OrderAmountCents,
			DiscountCents:    row.DiscountCents,
			PayableCents:     row.PayableCents,
			UserCouponID:     row.UserCouponID,
			SourceID:         row.SourceID,
			ExpireAt:         row.ExpireAt,
			CreatedAt:        row.CreatedAt,
		})
	}
	return items, total, nil
}

// ConfirmOrderRefund 在单一短事务内锁定正式单、拦截未履约完成与重复退款、写入 order_refunds 并更新订单为已退款。
func (r *orderRepository) ConfirmOrderRefund(ctx context.Context, input ConfirmOrderRefundInput) (model.AdminOrderRefund, error) {
	db, err := openAdminProductDB(ctx, r.manager, input.ProductID)
	if err != nil {
		return model.AdminOrderRefund{}, err
	}
	var out model.AdminOrderRefund
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		row, getErr := tx.Orders().GetByIDForUpdate(ctx, input.OrderID)
		if getErr != nil {
			return mapAdminOrderError(getErr)
		}
		if row.PayStatus != sharedmodel.OrderPayStatusPaid {
			return model.NewError(model.ErrorConflict, "ORDER_ALREADY_REFUNDED", "该订单已退款或正在退款中，请勿重复操作")
		}
		if row.FulfillStatus == sharedmodel.OrderFulfillStatusPending {
			return model.NewError(model.ErrorConflict, "ORDER_FULFILLMENT_IN_PROGRESS", "该订单权益正在异步发放中，请稍后几秒再发起退款")
		}
		affected, updErr := tx.Orders().MarkRefunded(ctx, row.ID, row.PaidCents, input.Now)
		if updErr != nil {
			return mapAdminOrderError(updErr)
		}
		if affected == 0 {
			return model.NewError(model.ErrorConflict, "ORDER_ALREADY_REFUNDED", "该订单已退款")
		}
		created, createErr := tx.OrderRefunds().Create(ctx, orderdata.OrderRefundCreateInput{
			RefundNo:        input.RefundNo,
			OrderID:         row.ID,
			OrderNo:         row.OrderNo,
			UserID:          row.UserID,
			PayChannel:      row.PayChannel,
			RefundCents:     row.PaidCents,
			UserCouponID:    row.UserCouponID,
			Reason:          input.Reason,
			OperatorAdminID: input.OperatorAdminID,
			RefundNotifyRaw: map[string]any{},
		})
		if createErr != nil {
			return mapAdminOrderError(createErr)
		}
		out = toAdminOrderRefundModel(created)
		return nil
	})
	return out, err
}

// ListRefunds 分页查询订单退款记录列表。
func (r *orderRepository) ListRefunds(ctx context.Context, productID int, filter model.AdminOrderRefundListFilter, page model.Page) ([]model.AdminOrderRefund, int, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := db.OrderRefunds().List(ctx, orderdata.OrderRefundListFilter{
		UserID:   filter.UserID,
		OrderNo:  filter.OrderNo,
		RefundNo: filter.RefundNo,
		Status:   filter.Status,
		Offset:   page.Offset(),
		Limit:    page.PageSize,
	})
	if err != nil {
		return nil, 0, mapAdminOrderError(err)
	}
	items := make([]model.AdminOrderRefund, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAdminOrderRefundModel(row))
	}
	return items, total, nil
}

// GetPaymentCallbackSetting 读取当前产品全局统一的支付/退款异步回调设置。
func (r *orderRepository) GetPaymentCallbackSetting(ctx context.Context, productID int) (sharedmodel.PaymentCallbackSetting, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return sharedmodel.PaymentCallbackSetting{}, err
	}
	return db.Settings().GetPaymentCallback(ctx)
}

// SavePaymentCallbackSetting 保存当前产品全局统一的支付/退款异步回调设置。
func (r *orderRepository) SavePaymentCallbackSetting(ctx context.Context, productID int, setting sharedmodel.PaymentCallbackSetting, operatorAdminID int) (sharedmodel.PaymentCallbackSetting, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return sharedmodel.PaymentCallbackSetting{}, err
	}
	return db.Settings().SavePaymentCallback(ctx, setting, &operatorAdminID)
}

// ListCallbacks 分页查询订单支付/退款外部回调通知任务列表（含状态、失败次数与最后错误）。
func (r *orderRepository) ListCallbacks(ctx context.Context, productID int, filter model.AdminOrderCallbackListFilter, page model.Page) ([]model.AdminOrderCallback, int, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := db.OrderCallbacks().List(ctx, orderdata.OrderCallbackListFilter{
		OrderNo:   filter.OrderNo,
		EventType: filter.EventType,
		Status:    filter.Status,
		Offset:    page.Offset(),
		Limit:     page.PageSize,
	})
	if err != nil {
		return nil, 0, mapAdminOrderError(err)
	}
	items := make([]model.AdminOrderCallback, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAdminOrderCallbackModel(row))
	}
	return items, total, nil
}

// ResetCallbackForRetry 将指定回调任务重置为待发送态，供后台手动重新触发推送。
func (r *orderRepository) ResetCallbackForRetry(ctx context.Context, productID, callbackID int, now time.Time) (model.AdminOrderCallback, error) {
	db, err := openAdminProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.AdminOrderCallback{}, err
	}
	updated, err := db.OrderCallbacks().ResetForManualRetry(ctx, callbackID, now)
	if err != nil {
		return model.AdminOrderCallback{}, mapAdminOrderError(err)
	}
	return toAdminOrderCallbackModel(updated), nil
}

// toAdminOrderModel 将正式订单与可选归因冷数据实体映射为管理端领域对象。
func toAdminOrderModel(row *productent.Order, extra *productent.OrderExtra) model.AdminOrder {
	params := row.Params
	if params == nil {
		params = map[string]any{}
	}
	out := model.AdminOrder{
		ID:               row.ID,
		OrderNo:          row.OrderNo,
		BizOrderNo:       row.BizOrderNo,
		SourceClient:     row.SourceClient,
		UserID:           row.UserID,
		PlanID:           row.PlanID,
		PlanType:         row.PlanType,
		PlanName:         row.PlanName,
		PlanSnapshot:     row.PlanSnapshot,
		Currency:         row.Currency,
		IsCustomPrice:    row.IsCustomPrice,
		PlanPriceCents:   row.PlanPriceCents,
		OrderAmountCents: row.OrderAmountCents,
		DiscountCents:    row.DiscountCents,
		PaidCents:        row.PaidCents,
		RefundedCents:    row.RefundedCents,
		UserCouponID:     row.UserCouponID,
		CouponID:         row.CouponID,
		PayChannel:       row.PayChannel,
		ChannelTradeNo:   row.ChannelTradeNo,
		PayStatus:        row.PayStatus,
		FulfillStatus:    row.FulfillStatus,
		NotifyURL:        row.NotifyURL,
		Params:           params,
		OrderCreatedAt:   row.OrderCreatedAt,
		PaidAt:           row.PaidAt,
		FulfilledAt:      row.FulfilledAt,
		RefundedAt:       row.RefundedAt,
	}
	if extra != nil {
		raw := extra.PayNotifyRaw
		if raw == nil {
			raw = map[string]any{}
		}
		out.Extra = &model.AdminOrderExtra{
			SourceID:     extra.SourceID,
			DeviceCode:   extra.DeviceCode,
			DeviceOS:     extra.DeviceOs,
			ClientIP:     extra.ClientIP,
			UserAgent:    extra.UserAgent,
			PayNotifyRaw: raw,
		}
	}
	return out
}

// toAdminOrderRefundModel 将退款单 Ent 实体映射为管理端领域对象。
func toAdminOrderRefundModel(row *productent.OrderRefund) model.AdminOrderRefund {
	return model.AdminOrderRefund{
		ID:              row.ID,
		RefundNo:        row.RefundNo,
		OrderID:         row.OrderID,
		OrderNo:         row.OrderNo,
		UserID:          row.UserID,
		PayChannel:      row.PayChannel,
		RefundCents:     row.RefundCents,
		UserCouponID:    row.UserCouponID,
		Status:          row.Status,
		ChannelRefundNo: row.ChannelRefundNo,
		Reason:          row.Reason,
		OperatorAdminID: row.OperatorAdminID,
		RefundedAt:      row.RefundedAt,
		CreatedAt:       row.CreatedAt,
	}
}

// toAdminOrderCallbackModel 将回调通知任务 Ent 实体映射为管理端领域对象。
func toAdminOrderCallbackModel(row *productent.OrderCallback) model.AdminOrderCallback {
	payload := row.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	respData := row.ResponseData
	if respData == nil {
		respData = map[string]any{}
	}
	return model.AdminOrderCallback{
		ID:           row.ID,
		OrderID:      row.OrderID,
		OrderNo:      row.OrderNo,
		RefundNo:     row.RefundNo,
		EventType:    row.EventType,
		NotifyURL:    row.NotifyURL,
		Payload:      payload,
		ResponseData: respData,
		Status:       row.Status,
		FailCount:    row.FailCount,
		MaxRetries:   row.MaxRetries,
		NextRetryAt:  row.NextRetryAt,
		LastHTTPCode: row.LastHTTPCode,
		LastError:    row.LastError,
		SucceededAt:  row.SucceededAt,
		CreatedAt:    row.CreatedAt,
		UpdatedAt:    row.UpdatedAt,
	}
}

// mapAdminOrderError 将产品子库订单与退款异常映射为稳定管理端错误码。
func mapAdminOrderError(err error) error {
	if err == nil {
		return nil
	}
	var domainErr *model.Error
	if errors.As(err, &domainErr) {
		return err
	}
	if productent.IsNotFound(err) {
		return model.NewError(model.ErrorNotFound, "ORDER_NOT_FOUND", "订单或回调记录不存在")
	}
	if productent.IsConstraintError(err) {
		return model.NewError(model.ErrorConflict, "ORDER_REFUND_CONFLICT", "该订单已存在退款记录，请勿重复提交")
	}
	return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
}
