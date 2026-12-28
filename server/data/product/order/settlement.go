package order

import (
	"context"
	stdsql "database/sql"
	"errors"
	"strings"
	"time"

	"project.com/data/product/coupon"
	"project.com/data/product/ent"
)

var (
	// ErrTempOrderNotFound 表示临时订单与正式订单均不存在（可能已超 3 天被自动清理）。
	ErrTempOrderNotFound = errors.New("temp order not found")
	// ErrPayAmountMismatch 表示三方回传实付金额与临时订单应付金额不一致。
	ErrPayAmountMismatch = errors.New("paid amount does not match temp order payable cents")
)

// SettleTempOrderInput 描述将未支付临时单原子转正为正式单所需的统一输入参数（供 common/api/admin 共享）。
type SettleTempOrderInput struct {
	OrderNo        string
	PayChannel     int
	PayAccountID   int
	ChannelTradeNo string
	PaidCents      int64
	PaidAt         time.Time
	PayNotifyRaw   map[string]any
}

// SettleTempOrderResult 描述统一转正事务的执行结果，显式区分首次入账、同渠道幂等重入与跨渠道重复付款。
type SettleTempOrderResult struct {
	Order                 *ent.Order
	AlreadyPaid           bool
	DuplicateCrossChannel bool
	ExistingPayChannel    int
	ExistingTradeNo       string
}

// SettleTempOrderTx 在调用方开启的产品子库事务内完成临时单转正、扩展归因留档、优惠券核销与临时单删除。
func SettleTempOrderTx(ctx context.Context, txClient *ent.Client, sqlDB *stdsql.DB, input SettleTempOrderInput) (*SettleTempOrderResult, error) {
	orderNo := strings.TrimSpace(input.OrderNo)
	tempProv := NewTempOrderProvider(txClient, sqlDB)
	orderProv := NewOrderProvider(txClient)
	extraProv := NewOrderExtraProvider(txClient)

	temp, err := tempProv.GetByOrderNoForUpdate(ctx, orderNo)
	if err != nil {
		if !ent.IsNotFound(err) {
			return nil, err
		}
		existing, getErr := orderProv.GetByOrderNo(ctx, orderNo)
		if getErr != nil {
			if ent.IsNotFound(getErr) {
				return nil, ErrTempOrderNotFound
			}
			return nil, getErr
		}
		sameChannel := existing.PayChannel == input.PayChannel
		sameTrade := strings.TrimSpace(existing.ChannelTradeNo) == strings.TrimSpace(input.ChannelTradeNo)
		if sameChannel && sameTrade {
			return &SettleTempOrderResult{Order: existing, AlreadyPaid: true}, nil
		}
		return &SettleTempOrderResult{
			Order:                 existing,
			AlreadyPaid:           true,
			DuplicateCrossChannel: true,
			ExistingPayChannel:    existing.PayChannel,
			ExistingTradeNo:       existing.ChannelTradeNo,
		}, nil
	}

	if input.PaidCents != temp.PayableCents {
		return nil, ErrPayAmountMismatch
	}
	paidAt := input.PaidAt
	if paidAt.IsZero() {
		paidAt = time.Now().UTC()
	}
	payAccountID := input.PayAccountID
	if payAccountID <= 0 {
		payAccountID = temp.PayAccountID
	}

	created, err := orderProv.Create(ctx, OrderCreateInput{
		OrderNo:          temp.OrderNo,
		BizOrderNo:       temp.BizOrderNo,
		SourceClient:     temp.SourceClient,
		UserID:           temp.UserID,
		PlanID:           temp.PlanID,
		PlanType:         temp.PlanType,
		PlanName:         temp.PlanName,
		PlanSnapshot:     temp.PlanSnapshot,
		Currency:         temp.Currency,
		IsCustomPrice:    temp.IsCustomPrice,
		PlanPriceCents:   temp.PlanPriceCents,
		OrderAmountCents: temp.OrderAmountCents,
		DiscountCents:    temp.DiscountCents,
		PaidCents:        input.PaidCents,
		UserCouponID:     temp.UserCouponID,
		CouponID:         temp.CouponID,
		PayChannel:       input.PayChannel,
		PayAccountID:     payAccountID,
		ChannelTradeNo:   strings.TrimSpace(input.ChannelTradeNo),
		NotifyURL:        temp.NotifyURL,
		Params:           temp.Params,
		OrderCreatedAt:   temp.CreatedAt,
		PaidAt:           paidAt,
	})
	if err != nil {
		return nil, err
	}

	if _, err = extraProv.Create(ctx, OrderExtraCreateInput{
		OrderID:      created.ID,
		OrderNo:      created.OrderNo,
		SourceID:     temp.SourceID,
		DeviceCode:   temp.DeviceCode,
		DeviceOS:     temp.DeviceOs,
		ClientIP:     temp.ClientIP,
		UserAgent:    temp.UserAgent,
		PayNotifyRaw: input.PayNotifyRaw,
	}); err != nil {
		return nil, err
	}

	if temp.UserCouponID > 0 {
		ucProv := coupon.NewUserCouponProvider(txClient)
		usageProv := coupon.NewCouponUsageProvider(txClient)
		if _, err = ucProv.MarkUsed(ctx, temp.UserCouponID, created.OrderNo, paidAt); err != nil {
			return nil, err
		}
		if _, err = usageProv.Create(ctx, coupon.UsageCreateInput{
			UserCouponID:  temp.UserCouponID,
			CouponID:      temp.CouponID,
			UserID:        temp.UserID,
			OrderNo:       created.OrderNo,
			DiscountCents: temp.DiscountCents,
			UsedAt:        paidAt,
		}); err != nil {
			return nil, err
		}
	}

	if err = tempProv.DeleteByID(ctx, temp.ID); err != nil {
		return nil, err
	}
	return &SettleTempOrderResult{Order: created}, nil
}
