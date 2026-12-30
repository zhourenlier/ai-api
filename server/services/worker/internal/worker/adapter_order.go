package worker

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	membershipdata "project.com/data/product/membership"
	orderdata "project.com/data/product/order"
	pointdata "project.com/data/product/point"
	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/pkg/webhook"
	"project.com/services/worker/consumer/handlers"
)

// productOrderEventStoreAdapter 将主库产品查询与产品子库订单/会员/优惠券/回调 DAO 适配为 Worker 窄接口。
type productOrderEventStoreAdapter struct {
	products            *defaultdata.ProductProvider
	manager             *productdata.ProductDBManager
	cache               *redisx.Cache
	location            *time.Location
	allowPrivateWebhook bool
	logger              *slog.Logger
}

// FulfillPaidOrderIdempotent 在目标产品子库单事务内幂等发放会员版本授权、更新履约状态、记渠道购买统计并创建外部回调任务。
func (a *productOrderEventStoreAdapter) FulfillPaidOrderIdempotent(
	ctx context.Context,
	productID int,
	consumerName, messageID string,
	payload messaging.ProductOrderPaidPayload,
) (handlers.OrderPaidFulfillResult, error) {
	target, err := resolveReadyProductTarget(ctx, a.products, a.manager, productID)
	if err != nil {
		return handlers.OrderPaidFulfillResult{}, err
	}
	db := target.DB
	now := time.Now().UTC()
	var result handlers.OrderPaidFulfillResult
	result.ProductKey = target.ProductKey
	result.QueueMode = target.QueueMode

	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		inserted, procErr := tx.ProcessedMessages().MarkProcessed(ctx, consumerName, messageID)
		if procErr != nil {
			return procErr
		}
		if !inserted {
			result.Duplicate = true
			return nil
		}
		ord, getErr := tx.Orders().GetByOrderNo(ctx, payload.OrderNo)
		if getErr != nil {
			return getErr
		}
		if ord.PlanType == sharedmodel.PlanTypeMembership {
			if err := grantMembershipFromOrderTx(ctx, tx, orderMembershipGrantInput{
				UserID:   ord.UserID,
				OrderNo:  ord.OrderNo,
				PlanID:   ord.PlanID,
				PlanInfo: ord.PlanSnapshot.PlanInfo,
				Now:      now,
			}); err != nil {
				return err
			}
		}
		if ord.PayStatus != sharedmodel.OrderPayStatusRefunded {
			if err := grantPointsFromOrderTx(ctx, tx, orderPointsInput{
				UserID:   ord.UserID,
				OrderNo:  ord.OrderNo,
				PlanType: ord.PlanType,
				PlanInfo: ord.PlanSnapshot.PlanInfo,
				Now:      now,
			}); err != nil {
				return err
			}
		}
		if _, err := tx.Orders().MarkFulfilled(ctx, ord.OrderNo, now); err != nil {
			return err
		}
		if payload.SourceID > 0 {
			if statErr := recordOrderBuySourceStatTx(ctx, tx, a.location, payload, now); statErr != nil {
				return statErr
			}
		}
		cbURL, cbErr := resolveEffectiveNotifyURL(ctx, tx, ord.NotifyURL)
		if cbErr != nil {
			return cbErr
		}
		if cbURL != "" {
			cb, _, createErr := tx.OrderCallbacks().CreateOrGet(ctx, orderdata.OrderCallbackCreateInput{
				OrderID:    ord.ID,
				OrderNo:    ord.OrderNo,
				RefundNo:   "",
				EventType:  sharedmodel.OrderCallbackEventPaid,
				NotifyURL:  cbURL,
				MaxRetries: sharedmodel.OrderCallbackDefaultMaxRetries,
				Payload: map[string]any{
					"event":              sharedmodel.OrderCallbackEventName(sharedmodel.OrderCallbackEventPaid),
					"orderNo":            ord.OrderNo,
					"duplicateOfOrderNo": ord.DuplicateOfOrderNo,
					"bizOrderNo":         ord.BizOrderNo,
					"sourceClient":       ord.SourceClient,
					"userId":             ord.UserID,
					"planId":             ord.PlanID,
					"planType":           ord.PlanType,
					"orderAmountCents":   ord.OrderAmountCents,
					"discountCents":      ord.DiscountCents,
					"paidCents":          ord.PaidCents,
					"payChannel":         ord.PayChannel,
					"payMchId":           ord.PayMchID,
					"channelOutTradeNo":  ord.ChannelOutTradeNo,
					"paidAt":             ord.PaidAt,
					"params":             ord.Params,
				},
			})
			if createErr != nil {
				return createErr
			}
			result.CallbackID = cb.ID
		}
		return nil
	})
	if err != nil {
		return handlers.OrderPaidFulfillResult{}, err
	}
	if !result.Duplicate {
		a.invalidateUserMembershipCache(ctx, productID, payload.UserID)
		a.invalidateUserPointsCache(ctx, productID, payload.UserID)
	}
	return result, nil
}

// RevokeRefundedOrderIdempotent 在目标产品子库单事务内幂等回收订单会员授权、原路退回优惠券、修正统计并创建退款回调任务。
func (a *productOrderEventStoreAdapter) RevokeRefundedOrderIdempotent(
	ctx context.Context,
	productID int,
	consumerName, messageID string,
	payload messaging.ProductOrderRefundedPayload,
) (handlers.OrderRefundedRevokeResult, error) {
	target, err := resolveReadyProductTarget(ctx, a.products, a.manager, productID)
	if err != nil {
		return handlers.OrderRefundedRevokeResult{}, err
	}
	db := target.DB
	now := time.Now().UTC()
	var result handlers.OrderRefundedRevokeResult
	result.ProductKey = target.ProductKey
	result.QueueMode = target.QueueMode

	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		inserted, procErr := tx.ProcessedMessages().MarkProcessed(ctx, consumerName, messageID)
		if procErr != nil {
			return procErr
		}
		if !inserted {
			result.Duplicate = true
			return nil
		}
		ord, getErr := tx.Orders().GetByOrderNo(ctx, payload.OrderNo)
		if getErr != nil {
			return getErr
		}
		if affected, revErr := tx.MembershipGrants().RevokeByOrderNo(ctx, ord.OrderNo, payload.OperatorAdminID, "订单退款自动回收", now); revErr != nil {
			return revErr
		} else if affected > 0 {
			if _, err := tx.UserMemberships().RecalculateFromGrants(ctx, tx.MembershipGrants(), ord.UserID, now); err != nil {
				return err
			}
		}
		if err := revokePointsFromOrderTx(ctx, tx, orderPointsInput{
			UserID:          ord.UserID,
			OrderNo:         ord.OrderNo,
			PlanType:        ord.PlanType,
			PlanInfo:        ord.PlanSnapshot.PlanInfo,
			OperatorAdminID: payload.OperatorAdminID,
			Now:             now,
		}); err != nil {
			return err
		}
		if ord.UserCouponID > 0 {
			returned, retErr := tx.UserCoupons().ReturnFromRefund(ctx, ord.UserID, ord.UserCouponID, ord.OrderNo, now)
			if retErr != nil {
				return retErr
			}
			if returned > 0 {
				if _, markErr := tx.CouponUsages().MarkRefundedByOrderNo(ctx, ord.OrderNo, now); markErr != nil {
					return markErr
				}
				stillHasActive, activeErr := tx.CouponUsages().HasActiveUsage(ctx, ord.CouponID, ord.UserID)
				if activeErr != nil {
					return activeErr
				}
				if decErr := tx.Coupons().DecrementUsed(ctx, ord.CouponID, !stillHasActive); decErr != nil {
					return decErr
				}
			}
		}
		if _, err := tx.Orders().MarkFulfillRevoked(ctx, ord.OrderNo, now); err != nil {
			return err
		}
		if _, err := tx.OrderRefunds().MarkSucceeded(ctx, payload.RefundNo, now); err != nil {
			return err
		}
		cbURL, cbErr := resolveEffectiveNotifyURL(ctx, tx, ord.NotifyURL)
		if cbErr != nil {
			return cbErr
		}
		if cbURL != "" {
			cb, _, createErr := tx.OrderCallbacks().CreateOrGet(ctx, orderdata.OrderCallbackCreateInput{
				OrderID:    ord.ID,
				OrderNo:    ord.OrderNo,
				RefundNo:   payload.RefundNo,
				EventType:  sharedmodel.OrderCallbackEventRefunded,
				NotifyURL:  cbURL,
				MaxRetries: sharedmodel.OrderCallbackDefaultMaxRetries,
				Payload: map[string]any{
					"event":        sharedmodel.OrderCallbackEventName(sharedmodel.OrderCallbackEventRefunded),
					"orderNo":      ord.OrderNo,
					"refundNo":     payload.RefundNo,
					"bizOrderNo":   ord.BizOrderNo,
					"sourceClient": ord.SourceClient,
					"userId":       ord.UserID,
					"refundCents":  payload.RefundCents,
					"reason":       payload.Reason,
					"refundedAt":   now,
					"params":       ord.Params,
				},
			})
			if createErr != nil {
				return createErr
			}
			result.CallbackID = cb.ID
		}
		return nil
	})
	if err != nil {
		return handlers.OrderRefundedRevokeResult{}, err
	}
	if !result.Duplicate {
		a.invalidateUserMembershipCache(ctx, productID, payload.UserID)
		a.invalidateUserPointsCache(ctx, productID, payload.UserID)
	}
	return result, nil
}

// orderPointsInput 封装订单支付发放或退款回收积分所需的上下文参数。
type orderPointsInput struct {
	UserID          int
	OrderNo         string
	PlanType        int
	PlanInfo        map[string]any
	OperatorAdminID int
	Now             time.Time
}

// grantPointsFromOrderTx 在订单支付履约事务内按套餐快照发放积分套餐基础/独立有效期赠分或会员套餐赠分。
func grantPointsFromOrderTx(ctx context.Context, tx *productdata.ProductData, input orderPointsInput) error {
	if input.PlanType == sharedmodel.PlanTypePoints {
		info, err := sharedmodel.DecodePointsPlanInfo(input.PlanInfo)
		if err != nil {
			return nil
		}
		baseCenti := info.Points.Centi()
		bonusCenti := info.BonusPoints.Centi()
		bonusExpireDays := info.EffectiveBonusExpireDays()
		// 若赠送积分存在且拥有独立有效期（如买永久分送 7 天临时分），拆分为基础与赠送双笔幂等入账；否则合并为单笔防碎片化。
		if bonusCenti > 0 && bonusExpireDays != info.ExpireDays {
			if err := grantSingleOrderPointsTx(ctx, tx, singleOrderPointsInput{
				Base:           input,
				PointsCenti:    baseCenti,
				ExpireDays:     info.ExpireDays,
				BizType:        sharedmodel.PointBizPlanPurchase,
				IdempotencyKey: "order_paid:" + input.OrderNo,
				Scene:          "plan_purchase",
				Remark:         "购买积分套餐入账: " + input.OrderNo,
			}); err != nil {
				return err
			}
			return grantSingleOrderPointsTx(ctx, tx, singleOrderPointsInput{
				Base:           input,
				PointsCenti:    bonusCenti,
				ExpireDays:     bonusExpireDays,
				BizType:        sharedmodel.PointBizPlanBonus,
				IdempotencyKey: "order_bonus:" + input.OrderNo,
				Scene:          "plan_bonus",
				Remark:         "购买积分套餐赠送积分: " + input.OrderNo,
			})
		}
		return grantSingleOrderPointsTx(ctx, tx, singleOrderPointsInput{
			Base:           input,
			PointsCenti:    baseCenti + bonusCenti,
			ExpireDays:     info.ExpireDays,
			BizType:        sharedmodel.PointBizPlanPurchase,
			IdempotencyKey: "order_paid:" + input.OrderNo,
			Scene:          "plan_purchase",
			Remark:         "购买积分套餐入账: " + input.OrderNo,
		})
	}
	if input.PlanType == sharedmodel.PlanTypeMembership {
		info, err := sharedmodel.DecodeMembershipPlanInfo(input.PlanInfo)
		if err != nil || info.BonusPoints.Centi() <= 0 {
			return nil
		}
		pointType := sharedmodel.PointTypePermanent
		var expireAt *time.Time
		if info.DurationUnit != sharedmodel.PlanDurationUnitLifetime {
			pointType = sharedmodel.PointTypeTemporary
			t := computeMembershipBonusExpireAt(input.Now, info.DurationUnit, info.DurationValue)
			expireAt = &t
		}
		_, _, err = tx.GrantPointDirectTx(ctx, pointdata.DirectGrantInput{
			UserID:               input.UserID,
			PointType:            pointType,
			BizType:              sharedmodel.PointBizPlanBonus,
			PointsCenti:          info.BonusPoints.Centi(),
			ExpireAt:             expireAt,
			SourceRef:            input.OrderNo,
			IdempotencyKey:       "order_bonus:" + input.OrderNo,
			EnforceOpIdempotency: true,
			Scene:                "membership_bonus",
			Remark:               "购买会员套餐赠送积分: " + input.OrderNo,
			OperatorType:         sharedmodel.PointOperatorSystem,
			Now:                  input.Now,
		})
		return err
	}
	return nil
}

// singleOrderPointsInput 封装单笔订单积分幂等入账所需的来源与有效期参数。
type singleOrderPointsInput struct {
	Base           orderPointsInput
	PointsCenti    int64
	ExpireDays     int
	BizType        int
	IdempotencyKey string
	Scene          string
	Remark         string
}

// grantSingleOrderPointsTx 按有效天数（0=永久，>0=临时）向订单对应用户执行单笔幂等积分入账。
func grantSingleOrderPointsTx(ctx context.Context, tx *productdata.ProductData, in singleOrderPointsInput) error {
	if in.PointsCenti <= 0 {
		return nil
	}
	pointType := sharedmodel.PointTypePermanent
	var expireAt *time.Time
	if in.ExpireDays > 0 {
		pointType = sharedmodel.PointTypeTemporary
		t := in.Base.Now.AddDate(0, 0, in.ExpireDays)
		expireAt = &t
	}
	_, _, err := tx.GrantPointDirectTx(ctx, pointdata.DirectGrantInput{
		UserID:               in.Base.UserID,
		PointType:            pointType,
		BizType:              in.BizType,
		PointsCenti:          in.PointsCenti,
		ExpireAt:             expireAt,
		SourceRef:            in.Base.OrderNo,
		IdempotencyKey:       in.IdempotencyKey,
		EnforceOpIdempotency: true,
		Scene:                in.Scene,
		Remark:               in.Remark,
		OperatorType:         sharedmodel.PointOperatorSystem,
		Now:                  in.Base.Now,
	})
	return err
}

// revokePointsFromOrderTx 在订单退款事务内计算原订单发放积分数与性质并优先从原对应桶回收（最多扣至 0 不出负分）。
func revokePointsFromOrderTx(ctx context.Context, tx *productdata.ProductData, input orderPointsInput) error {
	var targetCenti int64
	originPointType := sharedmodel.PointTypeTemporary
	if input.PlanType == sharedmodel.PlanTypePoints {
		if info, err := sharedmodel.DecodePointsPlanInfo(input.PlanInfo); err == nil {
			targetCenti = info.Points.Centi() + info.BonusPoints.Centi()
			if info.ExpireDays <= 0 {
				originPointType = sharedmodel.PointTypePermanent
			}
		}
	} else if input.PlanType == sharedmodel.PlanTypeMembership {
		if info, err := sharedmodel.DecodeMembershipPlanInfo(input.PlanInfo); err == nil {
			targetCenti = info.BonusPoints.Centi()
			if info.DurationUnit == sharedmodel.PlanDurationUnitLifetime {
				originPointType = sharedmodel.PointTypePermanent
			}
		}
	}
	if targetCenti <= 0 {
		return nil
	}
	_, err := tx.RevokePointByOrderRefundTx(ctx, pointdata.OrderRefundRevokeInput{
		UserID:          input.UserID,
		OrderNo:         input.OrderNo,
		OriginPointType: originPointType,
		TargetCenti:     targetCenti,
		OperatorAdminID: input.OperatorAdminID,
		Now:             input.Now,
	})
	return err
}

// computeMembershipBonusExpireAt 按会员套餐时长单位与数值计算附赠临时积分的到期时间。
func computeMembershipBonusExpireAt(now time.Time, unit string, value int) time.Time {
	switch unit {
	case sharedmodel.PlanDurationUnitDay:
		return now.AddDate(0, 0, value)
	case sharedmodel.PlanDurationUnitYear:
		return now.AddDate(value, 0, 0)
	default:
		return now.AddDate(0, value, 0)
	}
}

// invalidateUserPointsCache 在订单支付发放或退款回收积分后主动失效用户积分汇总缓存。
func (a *productOrderEventStoreAdapter) invalidateUserPointsCache(ctx context.Context, productID, userID int) {
	if a.cache == nil || userID <= 0 {
		return
	}
	if err := a.cache.DeleteDetached(ctx, 2*time.Second, rediskeys.UserPointsSummary(productID, userID)); err != nil && a.logger != nil {
		a.logger.Warn("invalidate user points summary cache failed", "product_id", productID, "user_id", userID, "error", err)
	}
}

// ExecuteCallback 读取外部回调任务并执行 5 秒超时带签名 HTTP POST；成功时合并回传数据集入 orders.params，失败时记录重试计划。
func (a *productOrderEventStoreAdapter) ExecuteCallback(ctx context.Context, productID, callbackID int) (handlers.OrderCallbackExecResult, error) {
	target, err := resolveReadyProductTarget(ctx, a.products, a.manager, productID)
	if err != nil {
		return handlers.OrderCallbackExecResult{}, err
	}
	db := target.DB
	cb, err := db.OrderCallbacks().GetByID(ctx, callbackID)
	if err != nil {
		return handlers.OrderCallbackExecResult{}, err
	}
	if cb.Status == sharedmodel.OrderCallbackStatusSucceeded {
		return handlers.OrderCallbackExecResult{Succeeded: true, ProductKey: target.ProductKey, QueueMode: target.QueueMode}, nil
	}
	setting, _ := db.Settings().GetPaymentCallback(ctx)
	res := webhook.Deliver(ctx, webhook.DeliverRequest{
		URL:                 cb.NotifyURL,
		SignSecret:          setting.SignSecret,
		Payload:             cb.Payload,
		Timeout:             webhook.DefaultTimeout,
		AllowPrivateNetwork: a.allowPrivateWebhook,
	})
	now := time.Now().UTC()
	if res.Succeeded {
		if err := db.OrderCallbacks().MarkSucceeded(ctx, cb.ID, res.HTTPCode, res.ResponseData, now); err != nil {
			return handlers.OrderCallbackExecResult{}, err
		}
		if len(res.CallbackData) > 0 {
			mergeErr := db.WithTx(ctx, func(tx *productdata.ProductData) error {
				return tx.Orders().MergeParamsByOrderNo(ctx, cb.OrderNo, res.CallbackData, now)
			})
			if mergeErr != nil && a.logger != nil {
				a.logger.Warn("merge callback response data into orders.params failed",
					"product_id", productID, "order_no", cb.OrderNo, "callback_id", cb.ID, "error", mergeErr)
			}
		}
		return handlers.OrderCallbackExecResult{
			Succeeded: true, HTTPCode: res.HTTPCode, ProductKey: target.ProductKey, QueueMode: target.QueueMode,
		}, nil
	}
	nextFailCount := cb.FailCount + 1
	nextStatus, _, err := db.OrderCallbacks().RecordFailure(ctx, cb.ID, nextFailCount, cb.MaxRetries, res.HTTPCode, res.ErrorMessage)
	if err != nil {
		return handlers.OrderCallbackExecResult{}, err
	}
	return handlers.OrderCallbackExecResult{
		Succeeded:   false,
		ShouldRetry: nextStatus == sharedmodel.OrderCallbackStatusRetrying,
		RetryDelay:  sharedmodel.OrderCallbackRetryDelay(nextFailCount),
		ProductKey:  target.ProductKey,
		QueueMode:   target.QueueMode,
		HTTPCode:    res.HTTPCode,
		FailCount:   nextFailCount,
	}, nil
}

// orderMembershipGrantInput 描述订单支付履约发放会员版本授权所需的聚合入参。
type orderMembershipGrantInput struct {
	UserID   int
	OrderNo  string
	PlanID   int
	PlanInfo map[string]any
	Now      time.Time
}

// grantMembershipFromOrderTx 解析订单套餐快照并在事务内幂等写入订单来源会员授权记录及重算用户会员状态。
func grantMembershipFromOrderTx(ctx context.Context, tx *productdata.ProductData, input orderMembershipGrantInput) error {
	info, err := sharedmodel.DecodeMembershipPlanInfo(input.PlanInfo)
	if err != nil {
		return fmt.Errorf("decode order membership plan_info: %w", err)
	}
	if _, getErr := tx.MembershipGrants().GetByOrderNo(ctx, input.OrderNo); getErr == nil {
		return nil
	}
	secs, isLifetime, err := sharedmodel.DurationToGrantedSeconds(info.DurationUnit, info.DurationValue, input.Now)
	if err != nil {
		return err
	}
	var endAt *time.Time
	if !isLifetime {
		t := input.Now.Add(time.Duration(secs) * time.Second)
		endAt = &t
	}
	if _, err := tx.MembershipGrants().Create(ctx, membershipdata.GrantCreateInput{
		UserID:         input.UserID,
		SourceType:     sharedmodel.MembershipGrantSourceOrder,
		OrderNo:        input.OrderNo,
		PlanID:         input.PlanID,
		Version:        info.Version,
		IsLifetime:     isLifetime,
		DurationUnit:   info.DurationUnit,
		DurationValue:  info.DurationValue,
		GrantedSeconds: secs,
		StartAt:        input.Now,
		EndAt:          endAt,
		Remark:         "订单支付自动授权",
	}); err != nil {
		return err
	}
	_, err = tx.UserMemberships().RecalculateFromGrants(ctx, tx.MembershipGrants(), input.UserID, input.Now)
	return err
}

// recordOrderBuySourceStatTx 在订单履约事务内记录渠道购买事件 PV，并在存在设备标识时按日明细判重累加 UV。
func recordOrderBuySourceStatTx(
	ctx context.Context,
	tx *productdata.ProductData,
	loc *time.Location,
	payload messaging.ProductOrderPaidPayload,
	now time.Time,
) error {
	if loc == nil {
		loc = time.UTC
	}
	localNow := now.In(loc)
	if err := tx.SourceDailyStats().IncrementTotal(ctx, localNow, payload.SourceID, sharedmodel.SourceEventBuy, now); err != nil {
		return err
	}
	deviceCode := strings.TrimSpace(payload.DeviceCode)
	if deviceCode == "" {
		return nil
	}
	dayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	dayEnd := dayStart.Add(24 * time.Hour)
	existsToday, err := tx.SourceEventLogs().ExistsInRange(ctx, payload.SourceID, sharedmodel.SourceEventBuy, deviceCode, dayStart, dayEnd)
	if err != nil {
		return err
	}
	if _, err := tx.SourceEventLogs().Create(ctx, productdata.SourceEventLogCreateInput{
		SourceID:   payload.SourceID,
		EventType:  sharedmodel.SourceEventBuy,
		Os:         payload.DeviceOS,
		DeviceCode: deviceCode,
		CreatedAt:  now,
	}); err != nil {
		return err
	}
	if !existsToday {
		return tx.SourceDailyStats().IncrementUnique(ctx, localNow, payload.SourceID, sharedmodel.SourceEventBuy, now)
	}
	return nil
}

// resolveEffectiveNotifyURL 解析最终生效的回调地址：订单级自定义 notify_url 优先，否则回退全局 settings.payment_callback。
func resolveEffectiveNotifyURL(ctx context.Context, tx *productdata.ProductData, orderNotifyURL string) (string, error) {
	if trimmed := strings.TrimSpace(orderNotifyURL); trimmed != "" {
		return trimmed, nil
	}
	setting, err := tx.Settings().GetPaymentCallback(ctx)
	if err != nil {
		return "", err
	}
	if !setting.Enabled {
		return "", nil
	}
	return strings.TrimSpace(setting.NotifyURL), nil
}

// invalidateUserMembershipCache 在会员权益变更后清理目标用户的 Redis 会员缓存。
func (a *productOrderEventStoreAdapter) invalidateUserMembershipCache(ctx context.Context, productID, userID int) {
	if a.cache == nil || userID <= 0 {
		return
	}
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := a.cache.Delete(cacheCtx, rediskeys.UserMembership(productID, userID)); err != nil && a.logger != nil {
		a.logger.Warn("worker invalidate user membership cache failed", "product_id", productID, "user_id", userID, "error", err)
	}
}
