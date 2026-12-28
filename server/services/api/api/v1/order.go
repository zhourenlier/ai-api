package v1

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	"project.com/services/api/model"
)

// OrderService 定义用户端单套餐算价试算、下单、优惠券/0元免付确认与订单查询的窄业务接口。
type OrderService interface {
	Preview(ctx context.Context, target model.ProductTarget, input model.OrderPreviewInput) (model.OrderPreviewResult, error)
	Create(ctx context.Context, target model.ProductTarget, input model.OrderCreateInput) (model.ClientOrderView, error)
	PayByCouponOrFree(ctx context.Context, target model.ProductTarget, userID int, orderNo, requestID string) (model.ClientOrderView, error)
	ListMyOrders(ctx context.Context, target model.ProductTarget, userID, page, pageSize int) ([]model.ClientOrderView, int, error)
	GetMyOrderByNo(ctx context.Context, target model.ProductTarget, userID int, orderNo string) (model.ClientOrderView, error)
	GetCheckoutSummary(ctx context.Context, target model.ProductTarget, userID int, orderNo, payToken string) (model.OrderCheckoutSummary, error)
	InitiatePay(ctx context.Context, target model.ProductTarget, input model.OrderPayInitiateInput) (model.OrderPayInitiateResult, error)
	SyncPay(ctx context.Context, target model.ProductTarget, input model.OrderPaySyncInput) (model.ClientOrderView, error)
}

type orderPreviewRequest struct {
	PlanID           int    `json:"planId"`
	UserCouponID     int    `json:"userCouponId"`
	CustomPriceCents *int64 `json:"customPriceCents"`
}

type orderCreateRequest struct {
	PlanID           int            `json:"planId"`
	UserCouponID     int            `json:"userCouponId"`
	CustomPriceCents *int64         `json:"customPriceCents"`
	BizOrderNo       string         `json:"bizOrderNo"`
	ClientRequestID  string         `json:"clientRequestId"`
	NotifyURL        string         `json:"notifyUrl"`
	Source           string         `json:"source"`
	Params           map[string]any `json:"params"`
}

type orderCouponPayRequest struct {
	OrderNo string `json:"orderNo"`
}

type orderPayInitiateRequest struct {
	OrderNo   string `json:"orderNo"`
	PayToken  string `json:"payToken"`
	Channel   int    `json:"channel"`
	TradeType string `json:"tradeType"`
	OAuthCode string `json:"oauthCode"`
	ReturnURL string `json:"returnUrl"`
}

type orderPaySyncRequest struct {
	OrderNo  string `json:"orderNo"`
	PayToken string `json:"payToken"`
}

// OrderServer 处理用户端单套餐算价、下单、优惠券/0元免费支付及订单查询 HTTP 接口。
type OrderServer struct {
	orders OrderService
}

// NewOrderServer 创建用户端订单 HTTP Handler。
func NewOrderServer(orders OrderService) *OrderServer {
	return &OrderServer{orders: orders}
}

// Preview 实时试算单套餐与可选优惠券的减免与应付金额。
func (s *OrderServer) Preview(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	var body orderPreviewRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	result, err := s.orders.Preview(ctx.Request.Context(), prod, model.OrderPreviewInput{
		UserID:           principal.UserID,
		PlanID:           body.PlanID,
		UserCouponID:     body.UserCouponID,
		CustomPriceCents: body.CustomPriceCents,
		IsInternal:       principal.Internal,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, result, "order preview calculated")
}

// Create 创建单套餐未支付临时订单（落 temp_orders；支持 sysKey 改价及 clientRequestId 幂等），成功返回 HTTP 201。
func (s *OrderServer) Create(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	var body orderCreateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	created, err := s.orders.Create(ctx.Request.Context(), prod, model.OrderCreateInput{
		UserID:           principal.UserID,
		PlanID:           body.PlanID,
		UserCouponID:     body.UserCouponID,
		CustomPriceCents: body.CustomPriceCents,
		BizOrderNo:       body.BizOrderNo,
		ClientRequestID:  body.ClientRequestID,
		NotifyURL:        body.NotifyURL,
		Params:           body.Params,
		SourceName:       body.Source,
		DeviceCode:       httpmw.GetDeviceCode(ctx),
		DeviceOS:         httpmw.GetDeviceOs(ctx),
		ClientIP:         ctx.ClientIP(),
		UserAgent:        ctx.Request.UserAgent(),
		IsInternal:       principal.Internal,
		SourceClient:     principal.ClientID,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Created(ctx, created, "order created")
}

// PayByCoupon 使用优惠券/0元免付完成订单支付（当减免后应付金额为 0 时迁入正式表并投递异步履约队列）。
func (s *OrderServer) PayByCoupon(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	var body orderCouponPayRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	requestID, _ := ctx.Get(httpx.RequestIDKey)
	requestIDVal, _ := requestID.(string)
	paid, err := s.orders.PayByCouponOrFree(ctx.Request.Context(), prod, principal.UserID, body.OrderNo, requestIDVal)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, paid, "order paid")
}

// CheckoutSummary 返回公共收银台展示所需的脱敏订单摘要（支持登录态或 URL 免登 payToken）。
func (s *OrderServer) CheckoutSummary(ctx *gin.Context) {
	prod, ok := requireClientProduct(ctx)
	if !ok {
		return
	}
	userID := optionalClientUserID(ctx)
	orderNo := strings.TrimSpace(ctx.Query("orderNo"))
	payToken := strings.TrimSpace(ctx.Query("payToken"))
	summary, err := s.orders.GetCheckoutSummary(ctx.Request.Context(), prod, userID, orderNo, payToken)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, summary, "order checkout summary fetched")
}

// InitiatePay 统一全渠道支付拉起入口（支持 0 元/券免付与支付宝 page/wap/app/qr，兼容免登 payToken 与登录态）。
func (s *OrderServer) InitiatePay(ctx *gin.Context) {
	prod, ok := requireClientProduct(ctx)
	if !ok {
		return
	}
	var body orderPayInitiateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	requestID, _ := ctx.Get(httpx.RequestIDKey)
	requestIDVal, _ := requestID.(string)
	result, err := s.orders.InitiatePay(ctx.Request.Context(), prod, model.OrderPayInitiateInput{
		UserID:    optionalClientUserID(ctx),
		OrderNo:   body.OrderNo,
		PayToken:  body.PayToken,
		Channel:   body.Channel,
		TradeType: body.TradeType,
		OAuthCode: body.OAuthCode,
		ReturnURL: body.ReturnURL,
		ClientIP:  ctx.ClientIP(),
		RequestID: requestIDVal,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, result, "payment initiated")
}

// SyncPay 主动向第三方网关查单并触发统一转正入账（供公共收银台回跳与扫码轮询使用）。
func (s *OrderServer) SyncPay(ctx *gin.Context) {
	prod, ok := requireClientProduct(ctx)
	if !ok {
		return
	}
	var body orderPaySyncRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	requestID, _ := ctx.Get(httpx.RequestIDKey)
	requestIDVal, _ := requestID.(string)
	order, err := s.orders.SyncPay(ctx.Request.Context(), prod, model.OrderPaySyncInput{
		UserID:    optionalClientUserID(ctx),
		OrderNo:   body.OrderNo,
		PayToken:  body.PayToken,
		RequestID: requestIDVal,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, order, "order payment synced")
}

// requireClientProduct 提取当前请求上下文中的产品目标对象，缺失时返回 400。
func requireClientProduct(ctx *gin.Context) (model.ProductTarget, bool) {
	productCtx, ok := httpmw.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return model.ProductTarget{}, false
	}
	return model.ProductTarget{
		ID:        productCtx.ID,
		Key:       productCtx.Key,
		QueueMode: productCtx.QueueMode,
	}, true
}

// optionalClientUserID 从可选鉴权上下文提取登录用户 ID，未登录（免登 payToken 场景）时返回 0。
func optionalClientUserID(ctx *gin.Context) int {
	if principal, ok := httpmw.GetUserPrincipal(ctx); ok && principal.UserID > 0 {
		return principal.UserID
	}
	return 0
}

// List 分页查询当前登录用户的已支付正式订单列表。
func (s *OrderServer) List(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(ctx.Query("page"))
	pageSize, _ := strconv.Atoi(ctx.Query("pageSize"))
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	items, total, err := s.orders.ListMyOrders(ctx.Request.Context(), prod, principal.UserID, page, pageSize)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct {
		Items    []model.ClientOrderView `json:"items"`
		Total    int                     `json:"total"`
		Page     int                     `json:"page"`
		PageSize int                     `json:"pageSize"`
	}{Items: items, Total: total, Page: page, PageSize: pageSize}, "orders loaded")
}

// Detail 按查询参数 orderNo 获取当前用户的订单详情（兼容未支付临时单与已支付正式单）。
func (s *OrderServer) Detail(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	orderNo := strings.TrimSpace(ctx.Query("orderNo"))
	item, err := s.orders.GetMyOrderByNo(ctx.Request.Context(), prod, principal.UserID, orderNo)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, item, "order loaded")
}
