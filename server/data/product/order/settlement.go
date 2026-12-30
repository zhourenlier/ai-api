package order

import (
	"context"
	stdsql "database/sql"
	"errors"
	"strings"
	"time"

	"project.com/data/product/coupon"
	"project.com/data/product/ent"
	sharedmodel "project.com/model"
)

var (
	// ErrTempOrderNotFound 表示临时订单与正式订单均不存在（可能已超 3 天被自动清理）。
	ErrTempOrderNotFound = errors.New("temp order not found")
	// ErrPayAmountMismatch 表示三方回传实付金额与临时订单应付金额不一致。
	ErrPayAmountMismatch = errors.New("paid amount does not match temp order payable cents")
)

// SettleTempOrderInput 描述将未支付临时单原子转正为正式单所需的统一输入参数（供 common/api/admin 共享）。
type SettleTempOrderInput struct {
	OrderNo           string
	PayChannel        int
	PayAccountID      int
	PayMchID          string
	ChannelTradeNo    string
	ChannelOutTradeNo string
	PaidCents         int64
	PaidAt            time.Time
	PayNotifyRaw      map[string]any
}

// SettleTempOrderResult 描述统一转正事务的执行结果，显式区分首次入账、同流水幂等重入与重复付款复制建单。
type SettleTempOrderResult struct {
	Order                 *ent.Order
	AlreadyPaid           bool
	DuplicateOrderCreated bool
	SourceOrderNo         string
}

// SettleTempOrderTx 在调用方开启的产品子库事务内完成临时单转正、扩展归因留档、优惠券核销；若原单已付且收到新渠道流水，则复制生成一笔新的独立正式订单。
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
		return settleDuplicatePaymentTx(ctx, orderProv, extraProv, orderNo, input)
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
		OrderNo:           temp.OrderNo,
		BizOrderNo:        temp.BizOrderNo,
		SourceClient:      temp.SourceClient,
		UserID:            temp.UserID,
		PlanID:            temp.PlanID,
		PlanType:          temp.PlanType,
		PlanName:          temp.PlanName,
		PlanSnapshot:      temp.PlanSnapshot,
		Currency:          temp.Currency,
		IsCustomPrice:     temp.IsCustomPrice,
		PlanPriceCents:    temp.PlanPriceCents,
		OrderAmountCents:  temp.OrderAmountCents,
		DiscountCents:     temp.DiscountCents,
		PaidCents:         input.PaidCents,
		UserCouponID:      temp.UserCouponID,
		CouponID:          temp.CouponID,
		PayChannel:        input.PayChannel,
		PayAccountID:      payAccountID,
		PayMchID:          strings.TrimSpace(input.PayMchID),
		ChannelTradeNo:    strings.TrimSpace(input.ChannelTradeNo),
		ChannelOutTradeNo: strings.TrimSpace(input.ChannelOutTradeNo),
		NotifyURL:         temp.NotifyURL,
		Params:            temp.Params,
		OrderCreatedAt:    temp.CreatedAt,
		PaidAt:            paidAt,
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
		if _, err = ucProv.MarkUsed(ctx, temp.UserID, temp.UserCouponID, created.OrderNo, paidAt); err != nil {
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

// settleDuplicatePaymentTx 在原订单已转正后先按 (pay_channel, channel_trade_no) 幂等查重，若确为新的一笔重复付款则锁原单复制生成新正式订单（不复制优惠券）。
func settleDuplicatePaymentTx(
	ctx context.Context,
	orderProv *OrderProvider,
	extraProv *OrderExtraProvider,
	sourceOrderNo string,
	input SettleTempOrderInput,
) (*SettleTempOrderResult, error) {
	tradeNo := strings.TrimSpace(input.ChannelTradeNo)
	if tradeNo != "" {
		if existingByTrade, err := orderProv.GetByChannelTradeNo(ctx, input.PayChannel, tradeNo); err == nil {
			return &SettleTempOrderResult{Order: existingByTrade, AlreadyPaid: true}, nil
		} else if !ent.IsNotFound(err) {
			return nil, err
		}
	}
	orig, err := orderProv.GetByOrderNoForUpdate(ctx, sourceOrderNo)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, ErrTempOrderNotFound
		}
		return nil, err
	}
	if orig.PayChannel == input.PayChannel && strings.TrimSpace(orig.ChannelTradeNo) == tradeNo {
		return &SettleTempOrderResult{Order: orig, AlreadyPaid: true}, nil
	}
	// 持有原单行锁后再次按渠道流水查重，避免同一笔重复付款并发回调在唯一索引上撞车导致 PostgreSQL 事务中止。
	if tradeNo != "" {
		if existingByTrade, err := orderProv.GetByChannelTradeNo(ctx, input.PayChannel, tradeNo); err == nil {
			return &SettleTempOrderResult{Order: existingByTrade, AlreadyPaid: true}, nil
		} else if !ent.IsNotFound(err) {
			return nil, err
		}
	}
	paidAt := input.PaidAt
	if paidAt.IsZero() {
		paidAt = time.Now().UTC()
	}
	newOrderNo := sharedmodel.GenerateOrderNo(paidAt)
	dup, err := orderProv.Create(ctx, OrderCreateInput{
		OrderNo:            newOrderNo,
		BizOrderNo:         orig.BizOrderNo,
		SourceClient:       orig.SourceClient,
		UserID:             orig.UserID,
		PlanID:             orig.PlanID,
		PlanType:           orig.PlanType,
		PlanName:           orig.PlanName,
		PlanSnapshot:       orig.PlanSnapshot,
		Currency:           orig.Currency,
		IsCustomPrice:      orig.IsCustomPrice,
		PlanPriceCents:     orig.PlanPriceCents,
		OrderAmountCents:   orig.OrderAmountCents,
		DiscountCents:      orig.DiscountCents,
		PaidCents:          input.PaidCents,
		UserCouponID:       0,
		CouponID:           0,
		PayChannel:         input.PayChannel,
		PayAccountID:       input.PayAccountID,
		PayMchID:           strings.TrimSpace(input.PayMchID),
		ChannelTradeNo:     tradeNo,
		ChannelOutTradeNo:  strings.TrimSpace(input.ChannelOutTradeNo),
		DuplicateOfOrderNo: orig.OrderNo,
		NotifyURL:          orig.NotifyURL,
		Params:             orig.Params,
		OrderCreatedAt:     orig.OrderCreatedAt,
		PaidAt:             paidAt,
	})
	if err != nil {
		return nil, err
	}
	origExtra, _ := extraProv.GetByOrderID(ctx, orig.ID)
	extraIn := OrderExtraCreateInput{
		OrderID:      dup.ID,
		OrderNo:      dup.OrderNo,
		PayNotifyRaw: input.PayNotifyRaw,
	}
	if origExtra != nil {
		extraIn.SourceID = origExtra.SourceID
		extraIn.DeviceCode = origExtra.DeviceCode
		extraIn.DeviceOS = origExtra.DeviceOs
		extraIn.ClientIP = origExtra.ClientIP
		extraIn.UserAgent = origExtra.UserAgent
	}
	if _, err = extraProv.Create(ctx, extraIn); err != nil {
		return nil, err
	}
	return &SettleTempOrderResult{
		Order:                 dup,
		AlreadyPaid:           false,
		DuplicateOrderCreated: true,
		SourceOrderNo:         orig.OrderNo,
	}, nil
}
