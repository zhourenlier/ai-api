package commerce

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	sharedmodel "project.com/model"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
)

// OrderService 定义管理端订单查询、退款、全局回调配置与回调任务监控重推的窄业务接口。
type OrderService interface {
	ListOrders(ctx context.Context, productID int, filter model.AdminOrderListFilter, page model.Page) ([]model.AdminOrder, int, error)
	GetOrderDetail(ctx context.Context, productID, orderID int) (model.AdminOrder, error)
	ListTempOrders(ctx context.Context, productID int, filter model.AdminTempOrderListFilter, page model.Page) ([]model.AdminTempOrder, int, error)
	RefundOrder(ctx context.Context, input model.AdminOrderRefundInput) (model.AdminOrderRefund, error)
	RetryFulfill(ctx context.Context, productID int, productKey, queueMode string, orderID int, requestID string) (model.AdminOrder, error)
	SyncTempOrderPay(ctx context.Context, productID int, productKey, queueMode string, tempOrderID int, requestID string) (model.AdminOrder, error)
	ListRefunds(ctx context.Context, productID int, filter model.AdminOrderRefundListFilter, page model.Page) ([]model.AdminOrderRefund, int, error)
	GetPaymentCallbackSetting(ctx context.Context, productID int) (sharedmodel.PaymentCallbackSetting, error)
	SavePaymentCallbackSetting(ctx context.Context, productID int, setting sharedmodel.PaymentCallbackSetting, operatorAdminID int) (sharedmodel.PaymentCallbackSetting, error)
	ListCallbacks(ctx context.Context, productID int, filter model.AdminOrderCallbackListFilter, page model.Page) ([]model.AdminOrderCallback, int, error)
	RetryCallback(ctx context.Context, productID int, productKey, queueMode string, callbackID int, requestID string) (model.AdminOrderCallback, error)
}

type adminOrderExtraDTO struct {
	SourceID     int            `json:"sourceId"`
	DeviceCode   string         `json:"deviceCode"`
	DeviceOS     int            `json:"deviceOs"`
	ClientIP     string         `json:"clientIp"`
	UserAgent    string         `json:"userAgent"`
	PayNotifyRaw map[string]any `json:"payNotifyRaw"`
}

type adminOrderResponse struct {
	ID                 int                           `json:"id"`
	OrderNo            string                        `json:"orderNo"`
	BizOrderNo         string                        `json:"bizOrderNo"`
	SourceClient       string                        `json:"sourceClient"`
	UserID             int                           `json:"userId"`
	PlanID             int                           `json:"planId"`
	PlanType           int                           `json:"planType"`
	PlanName           string                        `json:"planName"`
	PlanSnapshot       sharedmodel.OrderPlanSnapshot `json:"planSnapshot"`
	Currency           string                        `json:"currency"`
	IsCustomPrice      bool                          `json:"isCustomPrice"`
	PlanPriceCents     int64                         `json:"planPriceCents"`
	OrderAmountCents   int64                         `json:"orderAmountCents"`
	DiscountCents      int64                         `json:"discountCents"`
	PaidCents          int64                         `json:"paidCents"`
	RefundedCents      int64                         `json:"refundedCents"`
	UserCouponID       int                           `json:"userCouponId"`
	CouponID           int                           `json:"couponId"`
	PayChannel         int                           `json:"payChannel"`
	PayMchID           string                        `json:"payMchId"`
	ChannelTradeNo     string                        `json:"channelTradeNo"`
	ChannelOutTradeNo  string                        `json:"channelOutTradeNo"`
	DuplicateOfOrderNo string                        `json:"duplicateOfOrderNo,omitempty"`
	DerivedOrderNos    []string                      `json:"derivedOrderNos,omitempty"`
	PayStatus          int                           `json:"payStatus"`
	FulfillStatus      int                           `json:"fulfillStatus"`
	NotifyURL          string                        `json:"notifyUrl"`
	Params             map[string]any                `json:"params"`
	OrderCreatedAt     time.Time                     `json:"orderCreatedAt"`
	PaidAt             time.Time                     `json:"paidAt"`
	FulfilledAt        *time.Time                    `json:"fulfilledAt,omitempty"`
	RefundedAt         *time.Time                    `json:"refundedAt,omitempty"`
	Extra              *adminOrderExtraDTO           `json:"extra,omitempty"`
}

type adminTempOrderResponse struct {
	ID               int       `json:"id"`
	OrderNo          string    `json:"orderNo"`
	BizOrderNo       string    `json:"bizOrderNo"`
	SourceClient     string    `json:"sourceClient"`
	UserID           int       `json:"userId"`
	PlanID           int       `json:"planId"`
	PlanType         int       `json:"planType"`
	PlanName         string    `json:"planName"`
	Currency         string    `json:"currency"`
	IsCustomPrice    bool      `json:"isCustomPrice"`
	PlanPriceCents   int64     `json:"planPriceCents"`
	OrderAmountCents int64     `json:"orderAmountCents"`
	DiscountCents    int64     `json:"discountCents"`
	PayableCents     int64     `json:"payableCents"`
	UserCouponID     int       `json:"userCouponId"`
	SourceID         int       `json:"sourceId"`
	ExpireAt         time.Time `json:"expireAt"`
	CreatedAt        time.Time `json:"createdAt"`
}

type adminOrderRefundRequest struct {
	Reason string `json:"reason"`
}

type adminOrderRefundResponse struct {
	ID              int        `json:"id"`
	RefundNo        string     `json:"refundNo"`
	OrderID         int        `json:"orderId"`
	OrderNo         string     `json:"orderNo"`
	UserID          int        `json:"userId"`
	PayChannel      int        `json:"payChannel"`
	RefundCents     int64      `json:"refundCents"`
	UserCouponID    int        `json:"userCouponId"`
	Status          int        `json:"status"`
	ChannelRefundNo string     `json:"channelRefundNo"`
	Reason          string     `json:"reason"`
	OperatorAdminID int        `json:"operatorAdminId"`
	RefundedAt      *time.Time `json:"refundedAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
}

type adminPaymentCallbackSettingDTO struct {
	Enabled       bool   `json:"enabled"`
	NotifyURL     string `json:"notifyUrl"`
	SignSecret    string `json:"signSecret"`
	HasSignSecret bool   `json:"hasSignSecret"`
}

type adminOrderCallbackResponse struct {
	ID           int            `json:"id"`
	OrderID      int            `json:"orderId"`
	OrderNo      string         `json:"orderNo"`
	RefundNo     string         `json:"refundNo"`
	EventType    int            `json:"eventType"`
	NotifyURL    string         `json:"notifyUrl"`
	Payload      map[string]any `json:"payload"`
	ResponseData map[string]any `json:"responseData"`
	Status       int            `json:"status"`
	FailCount    int            `json:"failCount"`
	MaxRetries   int            `json:"maxRetries"`
	NextRetryAt  *time.Time     `json:"nextRetryAt,omitempty"`
	LastHTTPCode int            `json:"lastHttpCode"`
	LastError    string         `json:"lastError"`
	SucceededAt  *time.Time     `json:"succeededAt,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
	UpdatedAt    time.Time      `json:"updatedAt"`
}

// OrderServer 处理管理端订单列表、详情、临时订单、后台退款、全局回调设置与回调重推接口。
type OrderServer struct {
	orders OrderService
}

// NewOrderServer 创建管理端订单与回调 HTTP Handler。
func NewOrderServer(orders OrderService) *OrderServer {
	return &OrderServer{orders: orders}
}

// ListOrders 分页查询当前产品的已支付正式订单列表。
func (s *OrderServer) ListOrders(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	userID, err := parseOptInt(ctx.Query("userId"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "userId 必须为非负整数")
		return
	}
	planID, err := parseOptInt(ctx.Query("planId"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "planId 必须为非负整数")
		return
	}
	payStatus, err := parseOptInt(ctx.Query("payStatus"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "payStatus 必须为非负整数")
		return
	}
	fulfillStatus, err := parseOptInt(ctx.Query("fulfillStatus"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "fulfillStatus 必须为非负整数")
		return
	}
	currentPage := parsePage(ctx)
	onlyDupRaw := strings.ToLower(strings.TrimSpace(ctx.Query("onlyDuplicate")))
	items, total, err := s.orders.ListOrders(ctx.Request.Context(), prod.ID, model.AdminOrderListFilter{
		UserID:            userID,
		OrderNo:           strings.TrimSpace(ctx.Query("orderNo")),
		BizOrderNo:        strings.TrimSpace(ctx.Query("bizOrderNo")),
		ChannelOutTradeNo: strings.TrimSpace(ctx.Query("channelOutTradeNo")),
		PayMchID:          strings.TrimSpace(ctx.Query("payMchId")),
		OnlyDuplicate:     onlyDupRaw == "1" || onlyDupRaw == "true",
		PlanID:            planID,
		PayStatus:         payStatus,
		FulfillStatus:     fulfillStatus,
	}, currentPage)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]adminOrderResponse, 0, len(items))
	for _, item := range items {
		views = append(views, toAdminOrderResponse(item))
	}
	httpx.Success(ctx, pageResponse[adminOrderResponse]{
		Items: views, Total: total, Page: currentPage.Page, PageSize: currentPage.PageSize,
	}, "orders loaded")
}

// GetOrder 获取单笔正式订单详情（附带 order_extras 归因环境与原始回调报文）。
func (s *OrderServer) GetOrder(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	item, err := s.orders.GetOrderDetail(ctx.Request.Context(), prod.ID, parsePathID(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, toAdminOrderResponse(item), "order loaded")
}

// ListTempOrders 分页查询当前产品的未支付临时订单列表。
func (s *OrderServer) ListTempOrders(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	userID, err := parseOptInt(ctx.Query("userId"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "userId 必须为非负整数")
		return
	}
	planID, err := parseOptInt(ctx.Query("planId"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "planId 必须为非负整数")
		return
	}
	currentPage := parsePage(ctx)
	items, total, err := s.orders.ListTempOrders(ctx.Request.Context(), prod.ID, model.AdminTempOrderListFilter{
		UserID: userID, OrderNo: strings.TrimSpace(ctx.Query("orderNo")), PlanID: planID,
	}, currentPage)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]adminTempOrderResponse, 0, len(items))
	for _, item := range items {
		views = append(views, adminTempOrderResponse{
			ID:               item.ID,
			OrderNo:          item.OrderNo,
			BizOrderNo:       item.BizOrderNo,
			SourceClient:     item.SourceClient,
			UserID:           item.UserID,
			PlanID:           item.PlanID,
			PlanType:         item.PlanType,
			PlanName:         item.PlanName,
			Currency:         item.Currency,
			IsCustomPrice:    item.IsCustomPrice,
			PlanPriceCents:   item.PlanPriceCents,
			OrderAmountCents: item.OrderAmountCents,
			DiscountCents:    item.DiscountCents,
			PayableCents:     item.PayableCents,
			UserCouponID:     item.UserCouponID,
			SourceID:         item.SourceID,
			ExpireAt:         item.ExpireAt,
			CreatedAt:        item.CreatedAt,
		})
	}
	httpx.Success(ctx, pageResponse[adminTempOrderResponse]{
		Items: views, Total: total, Page: currentPage.Page, PageSize: currentPage.PageSize,
	}, "temp orders loaded")
}

// RefundOrder 对指定已支付正式订单发起整单退款，异步回收会员授权并原路退回优惠券。
func (s *OrderServer) RefundOrder(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	var body adminOrderRefundRequest
	_ = ctx.ShouldBindJSON(&body)
	targetID := parsePathID(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	actor := currentPrincipal(ctx)
	requestID, _ := ctx.Get(httpx.RequestIDKey)
	requestIDVal, _ := requestID.(string)
	refund, err := s.orders.RefundOrder(ctx.Request.Context(), model.AdminOrderRefundInput{
		ProductID:       prod.ID,
		ProductKey:      prod.Key,
		QueueMode:       prod.QueueMode,
		OrderID:         targetID,
		OperatorAdminID: actor.AdminID,
		Reason:          body.Reason,
		RequestID:       requestIDVal,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Created(ctx, toAdminOrderRefundResponse(refund), "order refund submitted")
}

// RetryFulfill 手动为滞留待履约或履约失败的已支付订单重新投递异步履约事件。
func (s *OrderServer) RetryFulfill(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	targetID := parsePathID(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	requestID, _ := ctx.Get(httpx.RequestIDKey)
	requestIDVal, _ := requestID.(string)
	updated, err := s.orders.RetryFulfill(ctx.Request.Context(), prod.ID, prod.Key, prod.QueueMode, targetID, requestIDVal)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, toAdminOrderResponse(updated), "order fulfillment retry queued")
}

// SyncTempOrderPay 手动向第三方网关查询未支付临时单状态并自动转正入账。
func (s *OrderServer) SyncTempOrderPay(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	tempOrderID := parsePathID(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(tempOrderID))
	requestID, _ := ctx.Get(httpx.RequestIDKey)
	requestIDVal, _ := requestID.(string)
	ord, err := s.orders.SyncTempOrderPay(ctx.Request.Context(), prod.ID, prod.Key, prod.QueueMode, tempOrderID, requestIDVal)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, toAdminOrderResponse(ord), "temp order payment synced")
}

// ListRefunds 分页查询订单退款记录列表。
func (s *OrderServer) ListRefunds(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	userID, err := parseOptInt(ctx.Query("userId"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "userId 必须为非负整数")
		return
	}
	statusPtr, err := parseOptInt(ctx.Query("status"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "status 必须为非负整数")
		return
	}
	currentPage := parsePage(ctx)
	items, total, err := s.orders.ListRefunds(ctx.Request.Context(), prod.ID, model.AdminOrderRefundListFilter{
		UserID:   userID,
		OrderNo:  strings.TrimSpace(ctx.Query("orderNo")),
		RefundNo: strings.TrimSpace(ctx.Query("refundNo")),
		Status:   statusPtr,
	}, currentPage)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]adminOrderRefundResponse, 0, len(items))
	for _, item := range items {
		views = append(views, toAdminOrderRefundResponse(item))
	}
	httpx.Success(ctx, pageResponse[adminOrderRefundResponse]{
		Items: views, Total: total, Page: currentPage.Page, PageSize: currentPage.PageSize,
	}, "order refunds loaded")
}

// GetPaymentCallbackSetting 查询当前产品的全局统一支付/退款异步回调配置。
func (s *OrderServer) GetPaymentCallbackSetting(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	setting, err := s.orders.GetPaymentCallbackSetting(ctx.Request.Context(), prod.ID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, adminPaymentCallbackSettingDTO{
		Enabled:       setting.Enabled,
		NotifyURL:     setting.NotifyURL,
		SignSecret:    sharedmodel.MaskSignSecret(setting.SignSecret),
		HasSignSecret: strings.TrimSpace(setting.SignSecret) != "",
	}, "payment callback setting loaded")
}

// UpdatePaymentCallbackSetting 修改当前产品的全局统一支付/退款异步回调配置。
func (s *OrderServer) UpdatePaymentCallbackSetting(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	var body adminPaymentCallbackSettingDTO
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	actor := currentPrincipal(ctx)
	saved, err := s.orders.SavePaymentCallbackSetting(ctx.Request.Context(), prod.ID, sharedmodel.PaymentCallbackSetting{
		Enabled:    body.Enabled,
		NotifyURL:  body.NotifyURL,
		SignSecret: body.SignSecret,
	}, actor.AdminID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, sharedmodel.SettingKeyPaymentCallback)
	httpx.Success(ctx, adminPaymentCallbackSettingDTO{
		Enabled:       saved.Enabled,
		NotifyURL:     saved.NotifyURL,
		SignSecret:    sharedmodel.MaskSignSecret(saved.SignSecret),
		HasSignSecret: strings.TrimSpace(saved.SignSecret) != "",
	}, "payment callback setting updated")
}

// ListCallbacks 分页查询订单支付/退款外部回调通知记录（含失败次数、状态与错误摘要）。
func (s *OrderServer) ListCallbacks(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	eventType, err := parseOptInt(ctx.Query("eventType"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "eventType 必须为非负整数")
		return
	}
	statusPtr, err := parseOptInt(ctx.Query("status"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "status 必须为非负整数")
		return
	}
	currentPage := parsePage(ctx)
	items, total, err := s.orders.ListCallbacks(ctx.Request.Context(), prod.ID, model.AdminOrderCallbackListFilter{
		OrderNo:   strings.TrimSpace(ctx.Query("orderNo")),
		EventType: eventType,
		Status:    statusPtr,
	}, currentPage)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]adminOrderCallbackResponse, 0, len(items))
	for _, item := range items {
		views = append(views, toAdminOrderCallbackResponse(item))
	}
	httpx.Success(ctx, pageResponse[adminOrderCallbackResponse]{
		Items: views, Total: total, Page: currentPage.Page, PageSize: currentPage.PageSize,
	}, "order callbacks loaded")
}

// RetryCallback 手动重新触发指定订单外部回调通知任务。
func (s *OrderServer) RetryCallback(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	targetID := parsePathID(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	requestID, _ := ctx.Get(httpx.RequestIDKey)
	requestIDVal, _ := requestID.(string)
	updated, err := s.orders.RetryCallback(ctx.Request.Context(), prod.ID, prod.Key, prod.QueueMode, targetID, requestIDVal)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, toAdminOrderCallbackResponse(updated), "order callback retry queued")
}

// toAdminOrderResponse 将正式订单领域对象转换为管理端响应 DTO。
func toAdminOrderResponse(item model.AdminOrder) adminOrderResponse {
	out := adminOrderResponse{
		ID:                 item.ID,
		OrderNo:            item.OrderNo,
		BizOrderNo:         item.BizOrderNo,
		SourceClient:       item.SourceClient,
		UserID:             item.UserID,
		PlanID:             item.PlanID,
		PlanType:           item.PlanType,
		PlanName:           item.PlanName,
		PlanSnapshot:       item.PlanSnapshot,
		Currency:           item.Currency,
		IsCustomPrice:      item.IsCustomPrice,
		PlanPriceCents:     item.PlanPriceCents,
		OrderAmountCents:   item.OrderAmountCents,
		DiscountCents:      item.DiscountCents,
		PaidCents:          item.PaidCents,
		RefundedCents:      item.RefundedCents,
		UserCouponID:       item.UserCouponID,
		CouponID:           item.CouponID,
		PayChannel:         item.PayChannel,
		PayMchID:           item.PayMchID,
		ChannelTradeNo:     item.ChannelTradeNo,
		ChannelOutTradeNo:  item.ChannelOutTradeNo,
		DuplicateOfOrderNo: item.DuplicateOfOrderNo,
		DerivedOrderNos:    item.DerivedOrderNos,
		PayStatus:          item.PayStatus,
		FulfillStatus:      item.FulfillStatus,
		NotifyURL:          item.NotifyURL,
		Params:             item.Params,
		OrderCreatedAt:     item.OrderCreatedAt,
		PaidAt:             item.PaidAt,
		FulfilledAt:        item.FulfilledAt,
		RefundedAt:         item.RefundedAt,
	}
	if item.Extra != nil {
		out.Extra = &adminOrderExtraDTO{
			SourceID:     item.Extra.SourceID,
			DeviceCode:   item.Extra.DeviceCode,
			DeviceOS:     item.Extra.DeviceOS,
			ClientIP:     item.Extra.ClientIP,
			UserAgent:    item.Extra.UserAgent,
			PayNotifyRaw: item.Extra.PayNotifyRaw,
		}
	}
	return out
}

// toAdminOrderRefundResponse 将退款单领域对象转换为管理端响应 DTO。
func toAdminOrderRefundResponse(item model.AdminOrderRefund) adminOrderRefundResponse {
	return adminOrderRefundResponse{
		ID:              item.ID,
		RefundNo:        item.RefundNo,
		OrderID:         item.OrderID,
		OrderNo:         item.OrderNo,
		UserID:          item.UserID,
		PayChannel:      item.PayChannel,
		RefundCents:     item.RefundCents,
		UserCouponID:    item.UserCouponID,
		Status:          item.Status,
		ChannelRefundNo: item.ChannelRefundNo,
		Reason:          item.Reason,
		OperatorAdminID: item.OperatorAdminID,
		RefundedAt:      item.RefundedAt,
		CreatedAt:       item.CreatedAt,
	}
}

// toAdminOrderCallbackResponse 将回调任务领域对象转换为管理端响应 DTO。
func toAdminOrderCallbackResponse(item model.AdminOrderCallback) adminOrderCallbackResponse {
	return adminOrderCallbackResponse{
		ID:           item.ID,
		OrderID:      item.OrderID,
		OrderNo:      item.OrderNo,
		RefundNo:     item.RefundNo,
		EventType:    item.EventType,
		NotifyURL:    item.NotifyURL,
		Payload:      item.Payload,
		ResponseData: item.ResponseData,
		Status:       item.Status,
		FailCount:    item.FailCount,
		MaxRetries:   item.MaxRetries,
		NextRetryAt:  item.NextRetryAt,
		LastHTTPCode: item.LastHTTPCode,
		LastError:    item.LastError,
		SucceededAt:  item.SucceededAt,
		CreatedAt:    item.CreatedAt,
		UpdatedAt:    item.UpdatedAt,
	}
}
