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
	prod, err := a.products.GetByID(ctx, productID)
	if err != nil {
		return handlers.OrderPaidFulfillResult{}, fmt.Errorf("load product %d: %w", productID, err)
	}
	db, err := a.manager.Get(ctx, productID)
	if err != nil {
		return handlers.OrderPaidFulfillResult{}, err
	}
	now := time.Now().UTC()
	var result handlers.OrderPaidFulfillResult
	result.ProductKey = prod.ProductKey
	result.QueueMode = prod.QueueMode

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
	prod, err := a.products.GetByID(ctx, productID)
	if err != nil {
		return handlers.OrderRefundedRevokeResult{}, fmt.Errorf("load product %d: %w", productID, err)
	}
	db, err := a.manager.Get(ctx, productID)
	if err != nil {
		return handlers.OrderRefundedRevokeResult{}, err
	}
	now := time.Now().UTC()
	var result handlers.OrderRefundedRevokeResult
	result.ProductKey = prod.ProductKey
	result.QueueMode = prod.QueueMode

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
		if ord.UserCouponID > 0 {
			returned, retErr := tx.UserCoupons().ReturnFromRefund(ctx, ord.UserCouponID, ord.OrderNo, now)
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
	}
	return result, nil
}

// ExecuteCallback 读取外部回调任务并执行 5 秒超时带签名 HTTP POST；成功时合并回传数据集入 orders.params，失败时记录重试计划。
func (a *productOrderEventStoreAdapter) ExecuteCallback(ctx context.Context, productID, callbackID int) (handlers.OrderCallbackExecResult, error) {
	prod, err := a.products.GetByID(ctx, productID)
	if err != nil {
		return handlers.OrderCallbackExecResult{}, fmt.Errorf("load product %d: %w", productID, err)
	}
	db, err := a.manager.Get(ctx, productID)
	if err != nil {
		return handlers.OrderCallbackExecResult{}, err
	}
	cb, err := db.OrderCallbacks().GetByID(ctx, callbackID)
	if err != nil {
		return handlers.OrderCallbackExecResult{}, err
	}
	if cb.Status == sharedmodel.OrderCallbackStatusSucceeded {
		return handlers.OrderCallbackExecResult{Succeeded: true, ProductKey: prod.ProductKey, QueueMode: prod.QueueMode}, nil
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
			Succeeded: true, HTTPCode: res.HTTPCode, ProductKey: prod.ProductKey, QueueMode: prod.QueueMode,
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
		ProductKey:  prod.ProductKey,
		QueueMode:   prod.QueueMode,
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
