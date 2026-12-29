package commerce

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/pkg/oauthx"
	"project.com/pkg/paygateway"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/api/internal/repository"
	"project.com/services/api/model"
)

const (
	orderIdempotencyTTL = 5 * time.Minute
	orderPayLockTTL     = 10 * time.Second
)

// OrderEventPublisher 定义订单支付确认后向 RabbitMQ（带主库 Outbox 兜底）投递履约事件的窄发布接口。
type OrderEventPublisher interface {
	Publish(ctx context.Context, event messaging.Event, queueMode, productKey string) error
}

// OrderUsecase 承载单套餐试算、创建临时订单（含防连点幂等与子系统改价/SSRF 防护）、统一收银台支付与主动查单业务逻辑。
type OrderUsecase struct {
	config      *conf.Configs
	orders      repository.OrderRepository
	gateways    *paygateway.Registry
	cipher      *paygateway.SecretCipher
	oauthCipher *oauthx.SecretCipher
	tokens      *paygateway.PayTokenCodec
	publisher   OrderEventPublisher
	cache       *redisx.Cache
	locker      *redisx.Locker
	logger      *slog.Logger
}

// NewOrderUsecase 创建用户端订单与统一支付业务用例。
func NewOrderUsecase(
	config *conf.Configs,
	orders repository.OrderRepository,
	gateways *paygateway.Registry,
	cipher *paygateway.SecretCipher,
	tokens *paygateway.PayTokenCodec,
	publisher OrderEventPublisher,
	cache *redisx.Cache,
	locker *redisx.Locker,
	logger *slog.Logger,
) *OrderUsecase {
	var oauthCipher *oauthx.SecretCipher
	if config != nil && strings.TrimSpace(config.OAuth.SecretKey) != "" {
		if sc, err := oauthx.NewSecretCipher(strings.TrimSpace(config.OAuth.SecretKey)); err == nil {
			oauthCipher = sc
		}
	}
	return &OrderUsecase{
		config:      config,
		orders:      orders,
		gateways:    gateways,
		cipher:      cipher,
		oauthCipher: oauthCipher,
		tokens:      tokens,
		publisher:   publisher,
		cache:       cache,
		locker:      locker,
		logger:      logger,
	}
}

// Preview 校验套餐与可选优惠券并实时试算订单应付金额。
func (u *OrderUsecase) Preview(ctx context.Context, target model.ProductTarget, input model.OrderPreviewInput) (model.OrderPreviewResult, error) {
	if input.PlanID <= 0 || input.UserID <= 0 {
		return model.OrderPreviewResult{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "套餐 ID 与用户 ID 必须为正整数")
	}
	return u.orders.Preview(ctx, target.ID, input, time.Now().UTC())
}

// Create 创建单套餐未支付临时订单（写入 temp_orders，支持 clientRequestId 5 分钟防连点幂等及 sysKey 改价/回调覆盖）。
func (u *OrderUsecase) Create(ctx context.Context, target model.ProductTarget, input model.OrderCreateInput) (model.ClientOrderView, error) {
	if input.PlanID <= 0 || input.UserID <= 0 {
		return model.ClientOrderView{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "套餐 ID 与用户 ID 必须为正整数")
	}
	input.BizOrderNo = strings.TrimSpace(input.BizOrderNo)
	if len(input.BizOrderNo) > 64 {
		return model.ClientOrderView{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "外部业务单号长度不能超过 64 个字符")
	}
	input.NotifyURL = strings.TrimSpace(input.NotifyURL)
	if input.NotifyURL != "" {
		if !input.IsInternal {
			return model.ClientOrderView{}, model.NewError(model.ErrorForbidden, "NOTIFY_URL_FORBIDDEN", "仅允许受信任内部子系统自定义回调地址")
		}
		if err := validateCallbackURL(input.NotifyURL); err != nil {
			return model.ClientOrderView{}, err
		}
	}
	normalizedParams, err := sharedmodel.NormalizeOrderParams(input.Params)
	if err != nil {
		return model.ClientOrderView{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", err.Error())
	}
	input.Params = normalizedParams
	input.ClientRequestID = strings.TrimSpace(input.ClientRequestID)
	if input.ClientRequestID != "" && u.cache != nil {
		idemKey := rediskeys.OrderCreateIdempotency(target.ID, input.UserID, input.ClientRequestID)
		var existingOrderNo string
		if raw, getErr := u.cache.GetBytes(ctx, idemKey); getErr == nil && json.Unmarshal(raw, &existingOrderNo) == nil && existingOrderNo != "" {
			if existing, orderErr := u.orders.GetMyOrderByNo(ctx, target.ID, input.UserID, existingOrderNo); orderErr == nil {
				u.attachCheckoutLink(ctx, target, &existing)
				return existing, nil
			}
		}
	}
	now := time.Now().UTC()
	orderNo := sharedmodel.GenerateOrderNo(now)
	created, err := u.orders.CreateTempOrder(ctx, target.ID, input, orderNo, now)
	if err != nil {
		return model.ClientOrderView{}, err
	}
	u.attachCheckoutLink(ctx, target, &created)
	if input.ClientRequestID != "" && u.cache != nil {
		idemKey := rediskeys.OrderCreateIdempotency(target.ID, input.UserID, input.ClientRequestID)
		_ = u.cache.SetJSON(ctx, idemKey, created.OrderNo, orderIdempotencyTTL)
	}
	return created, nil
}

// PayByCouponOrFree 通过统一支付确认入口完成 0 元/优惠券免付：短事务迁入正式表并立即投递 product.order.paid 异步队列事件。
func (u *OrderUsecase) PayByCouponOrFree(ctx context.Context, target model.ProductTarget, userID int, orderNo, requestID string) (model.ClientOrderView, error) {
	orderNo = strings.TrimSpace(orderNo)
	if orderNo == "" || userID <= 0 {
		return model.ClientOrderView{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "订单号与用户 ID 不能为空")
	}
	if u.gateways != nil {
		gw, gwErr := u.gateways.Get(sharedmodel.PayChannelCoupon)
		if gwErr != nil {
			return model.ClientOrderView{}, model.NewError(model.ErrorUnavailable, "PAYMENT_CHANNEL_UNAVAILABLE", "当前免付通道暂不可用")
		}
		if _, payErr := gw.InitiatePay(ctx, paygateway.PayRequest{OrderNo: orderNo, UserID: userID, PayableCents: 0}); payErr != nil {
			return model.ClientOrderView{}, model.NewError(model.ErrorInvalid, "COUPON_NOT_COVER_FULL_AMOUNT", payErr.Error())
		}
	}
	var confirmResult model.OrderPaidConfirmResult
	execConfirm := func(runCtx context.Context) error {
		var err error
		confirmResult, err = u.orders.ConfirmPaidByCouponOrFree(runCtx, target.ID, userID, orderNo, time.Now().UTC())
		return err
	}
	if u.locker != nil {
		lockKey := rediskeys.OrderPayLock(target.ID, orderNo)
		if err := u.locker.WithLock(ctx, lockKey, redisx.LockOptions{
			TTL:         orderPayLockTTL,
			WaitTimeout: 3 * time.Second,
		}, execConfirm); err != nil {
			return model.ClientOrderView{}, err
		}
	} else if err := execConfirm(ctx); err != nil {
		return model.ClientOrderView{}, err
	}
	if !confirmResult.AlreadyPaid && u.publisher != nil {
		evt, evtErr := messaging.NewProductEvent(messaging.EventProductOrderPaid, target.ID, requestID, messaging.ProductOrderPaidPayload{
			OrderID:    confirmResult.Order.ID,
			OrderNo:    confirmResult.Order.OrderNo,
			UserID:     userID,
			PlanID:     confirmResult.Order.PlanID,
			PlanType:   confirmResult.Order.PlanType,
			SourceID:   confirmResult.SourceID,
			PaidCents:  confirmResult.Order.PaidCents,
			DeviceCode: confirmResult.DeviceCode,
			DeviceOS:   confirmResult.DeviceOS,
		})
		if evtErr == nil {
			pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			if pubErr := u.publisher.Publish(pubCtx, evt, target.QueueMode, target.Key); pubErr != nil && u.logger != nil {
				u.logger.Warn("publish product.order.paid failed (outbox fallback handles retry)",
					"product_id", target.ID, "order_no", confirmResult.Order.OrderNo, "error", pubErr)
			}
		}
	}
	return confirmResult.Order, nil
}

// ListMyOrders 分页查询当前登录用户的已支付正式订单列表。
func (u *OrderUsecase) ListMyOrders(ctx context.Context, target model.ProductTarget, userID, page, pageSize int) ([]model.ClientOrderView, int, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	return u.orders.ListMyOrders(ctx, target.ID, userID, (page-1)*pageSize, pageSize)
}

// GetMyOrderByNo 按订单号查询当前用户的订单详情（同时兼容未支付临时单与已支付正式单）。
func (u *OrderUsecase) GetMyOrderByNo(ctx context.Context, target model.ProductTarget, userID int, orderNo string) (model.ClientOrderView, error) {
	orderNo = strings.TrimSpace(orderNo)
	if orderNo == "" {
		return model.ClientOrderView{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "订单号不能为空")
	}
	return u.orders.GetMyOrderByNo(ctx, target.ID, userID, orderNo)
}

// validateCallbackURL 校验业务子系统传入的单笔覆盖回调地址长度与协议合法性。
func validateCallbackURL(raw string) error {
	if len(raw) > 500 {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "回调地址长度不能超过 500 个字符")
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "回调地址必须为合法的 http 或 https URL")
	}
	return nil
}
