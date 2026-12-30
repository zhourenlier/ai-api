package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	coupondata "project.com/data/product/coupon"
	productent "project.com/data/product/ent"
	orderdata "project.com/data/product/order"
	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	"project.com/services/api/model"
)

// OrderRepository 定义用户端单套餐算价试算、临时单创建、统一免付确认（迁入正式表+拆写归因）与订单查询仓储接口。
type OrderRepository interface {
	Preview(ctx context.Context, productID int, input model.OrderPreviewInput, now time.Time) (model.OrderPreviewResult, error)
	CreateTempOrder(ctx context.Context, productID int, input model.OrderCreateInput, orderNo string, now time.Time) (model.ClientOrderView, error)
	ConfirmPaidByCouponOrFree(ctx context.Context, productID, userID int, orderNo string, now time.Time) (model.OrderPaidConfirmResult, error)
	ListMyOrders(ctx context.Context, productID, userID, offset, limit int) ([]model.ClientOrderView, int, error)
	GetMyOrderByNo(ctx context.Context, productID, userID int, orderNo string) (model.ClientOrderView, error)
	GetPaymentChannels(ctx context.Context, productID int) (sharedmodel.PaymentChannelsSetting, error)
	GetPaymentAccountByCode(ctx context.Context, code string) (*model.PaymentAccountRecord, error)
	GetPaymentAccountByID(ctx context.Context, id int) (*model.PaymentAccountRecord, error)
	GetOrderPayContext(ctx context.Context, productID int, orderNo string) (model.OrderPayContext, error)
	UpdateTempOrderPayAttempt(ctx context.Context, input model.UpdatePayAttemptInput) error
	SettleTempOrder(ctx context.Context, productID int, input model.SettleOrderInput) (model.OrderPaidConfirmResult, error)
	GetWechatOAuthSecretCipherByAppID(ctx context.Context, appID string) (string, error)
	FindUserWechatOpenID(ctx context.Context, productID, userID int, appID string) (string, error)
}

type orderRepository struct {
	manager   *productdata.ProductDBManager
	accounts  *defaultdata.PaymentAccountProvider
	oauthApps *defaultdata.OAuthAppProvider
	cache     *redisx.Cache
}

// NewOrderRepository 创建经 ProductDBManager、主库账号池与 Redis 读缓存路由的用户端订单仓储实现。
func NewOrderRepository(
	manager *productdata.ProductDBManager,
	accounts *defaultdata.PaymentAccountProvider,
	oauthApps *defaultdata.OAuthAppProvider,
	cache *redisx.Cache,
) OrderRepository {
	return &orderRepository{manager: manager, accounts: accounts, oauthApps: oauthApps, cache: cache}
}

// Preview 基于单套餐与可选优惠券实时试算原价、改价、减免金额与应付金额。
func (r *orderRepository) Preview(ctx context.Context, productID int, input model.OrderPreviewInput, now time.Time) (model.OrderPreviewResult, error) {
	db, err := openClientProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.OrderPreviewResult{}, err
	}
	planRow, err := db.Plans().GetActiveByID(ctx, input.PlanID)
	if err != nil {
		return model.OrderPreviewResult{}, mapClientOrderError(err)
	}
	orderAmount, isCustom, err := resolveOrderBaseAmount(planRow, input.CustomPriceCents, input.IsInternal)
	if err != nil {
		return model.OrderPreviewResult{}, err
	}
	discountCents := int64(0)
	payableCents := orderAmount
	if input.UserCouponID > 0 {
		uc, getErr := db.UserCoupons().GetByUserAndID(ctx, input.UserID, input.UserCouponID)
		if productent.IsNotFound(getErr) {
			uc, getErr = db.UserCoupons().GetByID(ctx, input.UserCouponID)
		}
		if getErr != nil {
			return model.OrderPreviewResult{}, mapClientOrderError(getErr)
		}
		if err := validateUserCouponUsable(uc, input.UserID, now); err != nil {
			return model.OrderPreviewResult{}, err
		}
		tpl, tplErr := db.Coupons().GetByID(ctx, uc.CouponID)
		if tplErr != nil {
			return model.OrderPreviewResult{}, mapClientOrderError(tplErr)
		}
		discountCents, payableCents, err = calculateDiscountForPlan(tpl, planRow, orderAmount)
		if err != nil {
			return model.OrderPreviewResult{}, err
		}
	}
	return model.OrderPreviewResult{
		PlanID:           planRow.ID,
		PlanType:         planRow.PlanType,
		PlanName:         planRow.Name,
		Currency:         planRow.Currency,
		PlanPriceCents:   planRow.PriceCents,
		OrderAmountCents: orderAmount,
		DiscountCents:    discountCents,
		PayableCents:     payableCents,
		IsCustomPrice:    isCustom,
		CanFreePay:       payableCents == 0,
	}, nil
}

// CreateTempOrder 在产品子库单一事务内校验套餐、改价权限、外部单号幂等性、绑定占用优惠券并写入 temp_orders 单表。
func (r *orderRepository) CreateTempOrder(ctx context.Context, productID int, input model.OrderCreateInput, orderNo string, now time.Time) (model.ClientOrderView, error) {
	db, err := openClientProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.ClientOrderView{}, err
	}
	if input.BizOrderNo != "" {
		if existing, findErr := db.Orders().GetByClientAndBizOrderNo(ctx, input.SourceClient, input.BizOrderNo); findErr == nil {
			return toClientOrderViewFromFormal(existing), nil
		}
		if existingTemp, findErr := db.TempOrders().GetByClientAndBizOrderNo(ctx, input.SourceClient, input.BizOrderNo); findErr == nil {
			return toClientOrderViewFromTemp(existingTemp), nil
		}
	}
	sourceID := resolveOrderSourceID(ctx, db, input.SourceName)
	var out model.ClientOrderView
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		planRow, getErr := tx.Plans().GetActiveByID(ctx, input.PlanID)
		if getErr != nil {
			return mapClientOrderError(getErr)
		}
		orderAmount, isCustom, priceErr := resolveOrderBaseAmount(planRow, input.CustomPriceCents, input.IsInternal)
		if priceErr != nil {
			return priceErr
		}
		discountCents := int64(0)
		payableCents := orderAmount
		couponID := 0
		if input.UserCouponID > 0 {
			uc, ucErr := tx.UserCoupons().GetByUserAndIDForUpdate(ctx, input.UserID, input.UserCouponID)
			if productent.IsNotFound(ucErr) {
				uc, ucErr = tx.UserCoupons().GetByID(ctx, input.UserCouponID)
			}
			if ucErr != nil {
				return mapClientOrderError(ucErr)
			}
			if err := validateUserCouponUsable(uc, input.UserID, now); err != nil {
				return err
			}
			tpl, tplErr := tx.Coupons().GetByID(ctx, uc.CouponID)
			if tplErr != nil {
				return mapClientOrderError(tplErr)
			}
			var calcErr error
			discountCents, payableCents, calcErr = calculateDiscountForPlan(tpl, planRow, orderAmount)
			if calcErr != nil {
				return calcErr
			}
			locked, lockErr := tx.UserCoupons().LockForOrder(ctx, input.UserID, uc.ID, orderNo, now)
			if lockErr != nil {
				return mapClientOrderError(lockErr)
			}
			if locked == 0 {
				return model.NewError(model.ErrorConflict, "COUPON_UNAVAILABLE", "优惠券已被占用或已过期")
			}
			couponID = tpl.ID
		}
		snapshot := sharedmodel.OrderPlanSnapshot{
			PlanID:           planRow.ID,
			PlanType:         planRow.PlanType,
			Code:             planRow.Code,
			Name:             planRow.Name,
			Currency:         planRow.Currency,
			PriceCents:       planRow.PriceCents,
			AllowCustomPrice: planRow.AllowCustomPrice,
			PaymentConfig:    planRow.PaymentConfig,
			PlanInfo:         planRow.PlanInfo,
		}
		created, createErr := tx.TempOrders().Create(ctx, orderdata.TempOrderCreateInput{
			OrderNo:          orderNo,
			BizOrderNo:       input.BizOrderNo,
			SourceClient:     input.SourceClient,
			UserID:           input.UserID,
			PlanID:           planRow.ID,
			PlanType:         planRow.PlanType,
			PlanName:         planRow.Name,
			PlanSnapshot:     snapshot,
			Currency:         planRow.Currency,
			IsCustomPrice:    isCustom,
			PlanPriceCents:   planRow.PriceCents,
			OrderAmountCents: orderAmount,
			DiscountCents:    discountCents,
			PayableCents:     payableCents,
			UserCouponID:     input.UserCouponID,
			CouponID:         couponID,
			NotifyURL:        input.NotifyURL,
			Params:           input.Params,
			SourceID:         sourceID,
			DeviceCode:       input.DeviceCode,
			DeviceOS:         input.DeviceOS,
			ClientIP:         input.ClientIP,
			UserAgent:        input.UserAgent,
			ExpireAt:         now.Add(sharedmodel.TempOrderDefaultTTL),
		})
		if createErr != nil {
			return mapClientOrderError(createErr)
		}
		out = toClientOrderViewFromTemp(created)
		return nil
	})
	return out, err
}

// ConfirmPaidByCouponOrFree 执行统一极速支付确认事务：校验 payable_cents==0，将 temp_orders 拆写迁入 orders + order_extras，删临时单并核销优惠券。
func (r *orderRepository) ConfirmPaidByCouponOrFree(ctx context.Context, productID, userID int, orderNo string, now time.Time) (model.OrderPaidConfirmResult, error) {
	db, err := openClientProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.OrderPaidConfirmResult{}, err
	}
	// 幂等检查：若订单已迁入正式表直接返回成功。
	if existing, getErr := db.Orders().GetByOrderNo(ctx, orderNo); getErr == nil {
		if existing.UserID != userID {
			return model.OrderPaidConfirmResult{}, model.NewError(model.ErrorNotFound, "ORDER_NOT_FOUND", "订单不存在")
		}
		return model.OrderPaidConfirmResult{
			Order:       toClientOrderViewFromFormal(existing),
			AlreadyPaid: true,
		}, nil
	}
	var out model.OrderPaidConfirmResult
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		tmp, getErr := tx.TempOrders().GetByOrderNoForUpdate(ctx, orderNo)
		if getErr != nil {
			if productent.IsNotFound(getErr) {
				if paid, paidErr := tx.Orders().GetByOrderNo(ctx, orderNo); paidErr == nil && paid.UserID == userID {
					out = model.OrderPaidConfirmResult{Order: toClientOrderViewFromFormal(paid), AlreadyPaid: true}
					return nil
				}
			}
			return mapClientOrderError(getErr)
		}
		if tmp.UserID != userID {
			return model.NewError(model.ErrorNotFound, "ORDER_NOT_FOUND", "订单不存在")
		}
		if !tmp.ExpireAt.After(now) {
			return model.NewError(model.ErrorConflict, "ORDER_EXPIRED", "订单已超过 3 天未支付有效期，无法支付")
		}
		if tmp.PayableCents != 0 {
			return model.NewError(model.ErrorInvalid, "COUPON_NOT_COVER_FULL_AMOUNT", "当前订单应付金额大于 0，无法使用优惠券/0元免付通道")
		}
		formal, createErr := tx.Orders().Create(ctx, orderdata.OrderCreateInput{
			OrderNo:          tmp.OrderNo,
			BizOrderNo:       tmp.BizOrderNo,
			SourceClient:     tmp.SourceClient,
			UserID:           tmp.UserID,
			PlanID:           tmp.PlanID,
			PlanType:         tmp.PlanType,
			PlanName:         tmp.PlanName,
			PlanSnapshot:     tmp.PlanSnapshot,
			Currency:         tmp.Currency,
			IsCustomPrice:    tmp.IsCustomPrice,
			PlanPriceCents:   tmp.PlanPriceCents,
			OrderAmountCents: tmp.OrderAmountCents,
			DiscountCents:    tmp.DiscountCents,
			PaidCents:        0,
			UserCouponID:     tmp.UserCouponID,
			CouponID:         tmp.CouponID,
			PayChannel:       sharedmodel.PayChannelCoupon,
			ChannelTradeNo:   "",
			NotifyURL:        tmp.NotifyURL,
			Params:           tmp.Params,
			OrderCreatedAt:   tmp.CreatedAt,
			PaidAt:           now,
		})
		if createErr != nil {
			return mapClientOrderError(createErr)
		}
		if _, extraErr := tx.OrderExtras().Create(ctx, orderdata.OrderExtraCreateInput{
			OrderID:      formal.ID,
			OrderNo:      formal.OrderNo,
			SourceID:     tmp.SourceID,
			DeviceCode:   tmp.DeviceCode,
			DeviceOS:     tmp.DeviceOs,
			ClientIP:     tmp.ClientIP,
			UserAgent:    tmp.UserAgent,
			PayNotifyRaw: map[string]any{},
		}); extraErr != nil {
			return mapClientOrderError(extraErr)
		}
		if delErr := tx.TempOrders().DeleteByID(ctx, tmp.ID); delErr != nil {
			return mapClientOrderError(delErr)
		}
		if tmp.UserCouponID > 0 {
			if err := consumeCouponOnPaidTx(ctx, tx, tmp, now); err != nil {
				return err
			}
		}
		out = model.OrderPaidConfirmResult{
			Order:      toClientOrderViewFromFormal(formal),
			SourceID:   tmp.SourceID,
			DeviceCode: tmp.DeviceCode,
			DeviceOS:   tmp.DeviceOs,
		}
		return nil
	})
	return out, err
}

// ListMyOrders 分页查询当前用户的已支付正式订单列表。
func (r *orderRepository) ListMyOrders(ctx context.Context, productID, userID, offset, limit int) ([]model.ClientOrderView, int, error) {
	db, err := openClientProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, 0, err
	}
	rows, total, err := db.Orders().List(ctx, orderdata.OrderListFilter{
		UserID: &userID,
		Offset: offset,
		Limit:  limit,
	})
	if err != nil {
		return nil, 0, mapClientOrderError(err)
	}
	items := make([]model.ClientOrderView, 0, len(rows))
	for _, row := range rows {
		items = append(items, toClientOrderViewFromFormal(row))
	}
	return items, total, nil
}

// GetMyOrderByNo 按订单号查询当前用户的订单详情（优先查正式表 orders，未命中回查未支付 temp_orders）。
func (r *orderRepository) GetMyOrderByNo(ctx context.Context, productID, userID int, orderNo string) (model.ClientOrderView, error) {
	db, err := openClientProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.ClientOrderView{}, err
	}
	if formal, getErr := db.Orders().GetByOrderNo(ctx, orderNo); getErr == nil {
		if formal.UserID != userID {
			return model.ClientOrderView{}, model.NewError(model.ErrorNotFound, "ORDER_NOT_FOUND", "订单不存在")
		}
		return toClientOrderViewFromFormal(formal), nil
	} else if !productent.IsNotFound(getErr) {
		return model.ClientOrderView{}, mapClientOrderError(getErr)
	}
	tmp, err := db.TempOrders().GetByOrderNo(ctx, orderNo)
	if err != nil {
		return model.ClientOrderView{}, mapClientOrderError(err)
	}
	if tmp.UserID != userID {
		return model.ClientOrderView{}, model.NewError(model.ErrorNotFound, "ORDER_NOT_FOUND", "订单不存在")
	}
	return toClientOrderViewFromTemp(tmp), nil
}

// consumeCouponOnPaidTx 在支付成功事务内完成优惠券核销、已使用人数维护与核销流水写入。
func consumeCouponOnPaidTx(ctx context.Context, tx *productdata.ProductData, tmp *productent.TempOrder, now time.Time) error {
	affected, err := tx.UserCoupons().MarkUsed(ctx, tmp.UserID, tmp.UserCouponID, tmp.OrderNo, now)
	if err != nil {
		return mapClientOrderError(err)
	}
	if affected == 0 {
		return model.NewError(model.ErrorConflict, "COUPON_UNAVAILABLE", "绑定的优惠券状态异常，无法核销")
	}
	hadActive, err := tx.CouponUsages().HasActiveUsage(ctx, tmp.CouponID, tmp.UserID)
	if err != nil {
		return mapClientOrderError(err)
	}
	if _, err := tx.CouponUsages().Create(ctx, coupondata.UsageCreateInput{
		CouponID:      tmp.CouponID,
		UserCouponID:  tmp.UserCouponID,
		UserID:        tmp.UserID,
		OrderNo:       tmp.OrderNo,
		DiscountCents: tmp.DiscountCents,
		UsedAt:        now,
	}); err != nil {
		return mapClientOrderError(err)
	}
	if err := tx.Coupons().IncrementUsed(ctx, tmp.CouponID, !hadActive); err != nil {
		return mapClientOrderError(err)
	}
	return nil
}

// resolveOrderBaseAmount 校验套餐类型（支持会员套餐与积分套餐）与改价权限（仅 sysKey 子系统且 allow_custom_price=true 允许改价）。
func resolveOrderBaseAmount(planRow *productent.Plan, customPriceCents *int64, isInternal bool) (int64, bool, error) {
	if !sharedmodel.IsValidPlanType(planRow.PlanType) {
		return 0, false, model.NewError(model.ErrorInvalid, "PLAN_TYPE_NOT_SUPPORTED_YET", "当前套餐类型暂不支持下单")
	}
	if customPriceCents == nil {
		return planRow.PriceCents, false, nil
	}
	if !isInternal || !planRow.AllowCustomPrice {
		return 0, false, model.NewError(model.ErrorForbidden, "CUSTOM_PRICE_FORBIDDEN", "当前请求无权自定义套餐价格")
	}
	if *customPriceCents < 0 {
		return 0, false, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "自定义价格不能为负数")
	}
	return *customPriceCents, true, nil
}

// validateUserCouponUsable 校验用户持券归属、未使用状态与有效期。
func validateUserCouponUsable(uc *productent.UserCoupon, userID int, now time.Time) error {
	if uc.UserID != userID {
		return model.NewError(model.ErrorNotFound, "USER_COUPON_NOT_FOUND", "优惠券不存在")
	}
	if uc.Status != sharedmodel.UserCouponStatusUnused {
		return model.NewError(model.ErrorConflict, "COUPON_UNAVAILABLE", "优惠券已被占用、已使用或已失效")
	}
	if !uc.ExpireAt.After(now) {
		return model.NewError(model.ErrorConflict, "COUPON_EXPIRED", "优惠券已过期")
	}
	return nil
}

// calculateDiscountForPlan 调用共享纯函数校验优惠券适用范围、门槛并计算最终减免与应付金额。
func calculateDiscountForPlan(tpl *productent.Coupon, planRow *productent.Plan, orderAmount int64) (int64, int64, error) {
	rule := sharedmodel.CouponRule{
		ScopeType:      tpl.ScopeType,
		PlanTypes:      tpl.PlanTypes,
		PlanIDs:        tpl.PlanIds,
		DiscountType:   tpl.DiscountType,
		DiscountValue:  tpl.DiscountValue,
		MinAmountCents: tpl.MinAmountCents,
	}
	discount, payable, err := sharedmodel.CalculateCouponDiscount(rule, planRow.PlanType, planRow.ID, orderAmount)
	if err != nil {
		return 0, orderAmount, model.NewError(model.ErrorInvalid, "COUPON_NOT_APPLICABLE", "该优惠券不适用于当前套餐或未满足最低使用门槛")
	}
	return discount, payable, nil
}

// resolveOrderSourceID 按渠道名解析产品库整数 source_id，未命中时自动归入 default 默认渠道。
func resolveOrderSourceID(ctx context.Context, db *productdata.ProductData, rawName string) int {
	name := strings.TrimSpace(rawName)
	if name == "" {
		name = sharedmodel.DefaultSourceName
	}
	if src, err := db.Sources().GetByName(ctx, name); err == nil && src != nil {
		return src.ID
	}
	if def, err := db.Sources().GetByName(ctx, sharedmodel.DefaultSourceName); err == nil && def != nil {
		return def.ID
	}
	return 0
}

// toClientOrderViewFromTemp 将未支付临时订单实体转换为客户端统一视图。
func toClientOrderViewFromTemp(row *productent.TempOrder) model.ClientOrderView {
	params := row.Params
	if params == nil {
		params = map[string]any{}
	}
	exp := row.ExpireAt
	return model.ClientOrderView{
		ID:               row.ID,
		OrderNo:          row.OrderNo,
		BizOrderNo:       row.BizOrderNo,
		IsTemp:           true,
		PlanID:           row.PlanID,
		PlanType:         row.PlanType,
		PlanName:         row.PlanName,
		Currency:         row.Currency,
		IsCustomPrice:    row.IsCustomPrice,
		PlanPriceCents:   row.PlanPriceCents,
		OrderAmountCents: row.OrderAmountCents,
		DiscountCents:    row.DiscountCents,
		PayableCents:     row.PayableCents,
		PaidCents:        0,
		UserCouponID:     row.UserCouponID,
		PayChannel:       0,
		PayStatus:        0,
		FulfillStatus:    0,
		Params:           params,
		ExpireAt:         &exp,
		CreatedAt:        row.CreatedAt,
	}
}

// toClientOrderViewFromFormal 将已支付正式订单实体转换为客户端统一视图。
func toClientOrderViewFromFormal(row *productent.Order) model.ClientOrderView {
	params := row.Params
	if params == nil {
		params = map[string]any{}
	}
	paidAt := row.PaidAt
	return model.ClientOrderView{
		ID:               row.ID,
		OrderNo:          row.OrderNo,
		BizOrderNo:       row.BizOrderNo,
		IsTemp:           false,
		PlanID:           row.PlanID,
		PlanType:         row.PlanType,
		PlanName:         row.PlanName,
		Currency:         row.Currency,
		IsCustomPrice:    row.IsCustomPrice,
		PlanPriceCents:   row.PlanPriceCents,
		OrderAmountCents: row.OrderAmountCents,
		DiscountCents:    row.DiscountCents,
		PayableCents:     0,
		PaidCents:        row.PaidCents,
		UserCouponID:     row.UserCouponID,
		PayChannel:       row.PayChannel,
		PayStatus:        row.PayStatus,
		FulfillStatus:    row.FulfillStatus,
		Params:           params,
		CreatedAt:        row.OrderCreatedAt,
		PaidAt:           &paidAt,
		FulfilledAt:      row.FulfilledAt,
		RefundedAt:       row.RefundedAt,
	}
}

// mapClientOrderError 将产品子库订单操作异常映射为稳定 C 端领域错误码。
func mapClientOrderError(err error) error {
	if err == nil {
		return nil
	}
	var domainErr *model.Error
	if errors.As(err, &domainErr) {
		return err
	}
	if productent.IsNotFound(err) {
		return model.NewError(model.ErrorNotFound, "ORDER_OR_RESOURCE_NOT_FOUND", "订单、套餐或优惠券不存在")
	}
	if productent.IsConstraintError(err) {
		return model.NewError(model.ErrorConflict, "ORDER_CONFLICT", "订单号或外部业务单号已存在，请勿重复提交")
	}
	return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
}
