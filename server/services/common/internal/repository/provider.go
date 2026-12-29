// Package repository 提供公共网关服务的主库与多产品子库仓储适配实现。
package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/wire"
	defaultdata "project.com/data/default"
	defaultent "project.com/data/default/ent"
	productdata "project.com/data/product"
	productent "project.com/data/product/ent"
	orderdata "project.com/data/product/order"
	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	commonmodel "project.com/services/common/model"
)

const webhookAccountCacheTTL = 5 * time.Minute

// WebhookRepository 定义第三方支付与退款异步回调所需的跨库仓储接口。
type WebhookRepository interface {
	GetAccountByCode(ctx context.Context, code string) (*commonmodel.AccountRecord, error)
	GetAccountByID(ctx context.Context, id int) (*commonmodel.AccountRecord, error)
	FindEnabledAccountByProviderAndAppID(ctx context.Context, provider int, appID string) (*commonmodel.AccountRecord, error)
	GetProductRoute(ctx context.Context, productID int) (commonmodel.ProductRoute, error)
	SettleTempOrder(ctx context.Context, productID int, input commonmodel.SettleInput) (commonmodel.SettleResult, error)
	ConfirmAsyncRefund(ctx context.Context, productID int, input commonmodel.RefundConfirmInput) (commonmodel.RefundConfirmResult, error)
	AbortAsyncRefund(ctx context.Context, productID int, input commonmodel.RefundAbortInput) (string, error)
}

type webhookRepository struct {
	products *defaultdata.ProductProvider
	accounts *defaultdata.PaymentAccountProvider
	manager  *productdata.ProductDBManager
	cache    *redisx.Cache
}

// NewWebhookRepository 创建公共网关回调仓储实例（支持 5 分钟 Redis 账号读穿缓存）。
func NewWebhookRepository(
	products *defaultdata.ProductProvider,
	accounts *defaultdata.PaymentAccountProvider,
	manager *productdata.ProductDBManager,
	cache *redisx.Cache,
) WebhookRepository {
	return &webhookRepository{
		products: products,
		accounts: accounts,
		manager:  manager,
		cache:    cache,
	}
}

// GetAccountByCode 按账号唯一编码 O(1) 查询主库收单账号（优先走 5 分钟 Redis 共享缓存，异常自动降级回源 DB）。
func (r *webhookRepository) GetAccountByCode(ctx context.Context, code string) (*commonmodel.AccountRecord, error) {
	cacheKey := rediskeys.PaymentAccountByCode(code)
	if r.cache != nil {
		if raw, err := r.cache.GetBytes(ctx, cacheKey); err == nil {
			var cached commonmodel.AccountRecord
			if json.Unmarshal(raw, &cached) == nil && cached.ID > 0 {
				return &cached, nil
			}
		}
	}
	row, err := r.accounts.GetByCode(ctx, code)
	if err != nil {
		if defaultent.IsNotFound(err) {
			return nil, commonmodel.ErrPaymentAccountNotFound
		}
		return nil, err
	}
	rec := toAccountRecord(row)
	if r.cache != nil && rec != nil {
		_ = r.cache.SetJSON(ctx, cacheKey, rec, webhookAccountCacheTTL)
	}
	return rec, nil
}

// GetAccountByID 按主键 ID 查询主库收单账号（优先走 5 分钟 Redis 共享缓存）。
func (r *webhookRepository) GetAccountByID(ctx context.Context, id int) (*commonmodel.AccountRecord, error) {
	cacheKey := rediskeys.PaymentAccountByID(id)
	if r.cache != nil {
		if raw, err := r.cache.GetBytes(ctx, cacheKey); err == nil {
			var cached commonmodel.AccountRecord
			if json.Unmarshal(raw, &cached) == nil && cached.ID > 0 {
				return &cached, nil
			}
		}
	}
	row, err := r.accounts.GetByID(ctx, id)
	if err != nil {
		if defaultent.IsNotFound(err) {
			return nil, commonmodel.ErrPaymentAccountNotFound
		}
		return nil, err
	}
	rec := toAccountRecord(row)
	if r.cache != nil && rec != nil {
		_ = r.cache.SetJSON(ctx, cacheKey, rec, webhookAccountCacheTTL)
	}
	return rec, nil
}

// FindEnabledAccountByProviderAndAppID 按渠道与 AppID 反查启用中的收单账号（兜底无 account_code 路由）。
func (r *webhookRepository) FindEnabledAccountByProviderAndAppID(ctx context.Context, provider int, appID string) (*commonmodel.AccountRecord, error) {
	row, err := r.accounts.FindEnabledByProviderAndAppID(ctx, provider, appID)
	if err != nil {
		if defaultent.IsNotFound(err) {
			return nil, commonmodel.ErrPaymentAccountNotFound
		}
		return nil, err
	}
	return toAccountRecord(row), nil
}

// GetProductRoute 查询目标产品用于 MQ 路由的 key 与 queueMode。
func (r *webhookRepository) GetProductRoute(ctx context.Context, productID int) (commonmodel.ProductRoute, error) {
	prod, err := r.products.GetByID(ctx, productID)
	if err != nil {
		return commonmodel.ProductRoute{}, err
	}
	return commonmodel.ProductRoute{
		ID:        prod.ID,
		Key:       prod.ProductKey,
		QueueMode: prod.QueueMode,
	}, nil
}

// SettleTempOrder 调用产品子库共享原子转正事务完成临时单入账。
func (r *webhookRepository) SettleTempOrder(ctx context.Context, productID int, input commonmodel.SettleInput) (commonmodel.SettleResult, error) {
	db, err := r.manager.Get(ctx, productID)
	if err != nil {
		return commonmodel.SettleResult{}, err
	}
	res, err := db.SettleTempOrder(ctx, orderdata.SettleTempOrderInput{
		OrderNo:           input.OrderNo,
		PayChannel:        input.PayChannel,
		PayAccountID:      input.PayAccountID,
		PayMchID:          input.PayMchID,
		ChannelTradeNo:    input.ChannelTradeNo,
		ChannelOutTradeNo: input.ChannelOutTradeNo,
		PaidCents:         input.PaidCents,
		PaidAt:            input.PaidAt,
		PayNotifyRaw:      input.PayNotifyRaw,
	})
	if err != nil {
		if errors.Is(err, orderdata.ErrTempOrderNotFound) {
			return commonmodel.SettleResult{}, commonmodel.ErrTempOrderNotFound
		}
		return commonmodel.SettleResult{}, err
	}
	out := commonmodel.SettleResult{
		OrderID:               res.Order.ID,
		OrderNo:               res.Order.OrderNo,
		UserID:                res.Order.UserID,
		PlanID:                res.Order.PlanID,
		PlanType:              res.Order.PlanType,
		PaidCents:             res.Order.PaidCents,
		AlreadyPaid:           res.AlreadyPaid,
		DuplicateOrderCreated: res.DuplicateOrderCreated,
		SourceOrderNo:         res.SourceOrderNo,
	}
	if extra, extraErr := db.OrderExtras().GetByOrderID(ctx, res.Order.ID); extraErr == nil && extra != nil {
		out.SourceID = extra.SourceID
		out.DeviceCode = extra.DeviceCode
		out.DeviceOS = extra.DeviceOs
	}
	return out, nil
}

// ConfirmAsyncRefund 落盘第三方异步退款通知结果并返回待投递退款完成事件所需的上下文。
func (r *webhookRepository) ConfirmAsyncRefund(ctx context.Context, productID int, input commonmodel.RefundConfirmInput) (commonmodel.RefundConfirmResult, error) {
	db, err := r.manager.Get(ctx, productID)
	if err != nil {
		return commonmodel.RefundConfirmResult{}, err
	}
	var refund *productent.OrderRefund
	if strings.TrimSpace(input.RefundNo) != "" {
		refund, err = db.OrderRefunds().GetByRefundNo(ctx, strings.TrimSpace(input.RefundNo))
	} else {
		refund, err = db.OrderRefunds().GetByOrderNo(ctx, strings.TrimSpace(input.OrderNo))
	}
	if err != nil {
		if productent.IsNotFound(err) {
			return commonmodel.RefundConfirmResult{}, commonmodel.ErrOrderRefundNotFound
		}
		return commonmodel.RefundConfirmResult{}, err
	}
	var affected int
	if err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		var markErr error
		affected, markErr = tx.Orders().MarkRefunded(ctx, refund.OrderID, refund.RefundCents, input.Now)
		if markErr != nil {
			return markErr
		}
		return tx.OrderRefunds().UpdateChannelResult(ctx, refund.RefundNo, input.ChannelRefundNo, input.RawPayload, input.Now)
	}); err != nil {
		return commonmodel.RefundConfirmResult{}, err
	}
	return commonmodel.RefundConfirmResult{
		RefundNo:        refund.RefundNo,
		OrderID:         refund.OrderID,
		OrderNo:         refund.OrderNo,
		UserID:          refund.UserID,
		UserCouponID:    refund.UserCouponID,
		RefundCents:     refund.RefundCents,
		OperatorAdminID: refund.OperatorAdminID,
		Reason:          refund.Reason,
		AlreadyFinished: refund.Status == sharedmodel.OrderRefundStatusSucceeded || affected == 0,
	}, nil
}

// AbortAsyncRefund 当三方退款异步通知确认永久失败或关闭时，原子回滚订单为已支付（1）并标记退款单失败（3）允许重试，返回实际回滚的订单号。
func (r *webhookRepository) AbortAsyncRefund(ctx context.Context, productID int, input commonmodel.RefundAbortInput) (string, error) {
	db, err := r.manager.Get(ctx, productID)
	if err != nil {
		return "", err
	}
	var refund *productent.OrderRefund
	if strings.TrimSpace(input.RefundNo) != "" {
		refund, err = db.OrderRefunds().GetByRefundNo(ctx, strings.TrimSpace(input.RefundNo))
	} else {
		refund, err = db.OrderRefunds().GetByOrderNo(ctx, strings.TrimSpace(input.OrderNo))
	}
	if err != nil {
		if productent.IsNotFound(err) {
			return "", commonmodel.ErrOrderRefundNotFound
		}
		return "", err
	}
	if refund.Status != sharedmodel.OrderRefundStatusProcessing {
		return refund.OrderNo, nil
	}
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		if _, err := tx.Orders().RollbackRefundingToPaid(ctx, refund.OrderID, input.Now); err != nil {
			return err
		}
		_, err := tx.OrderRefunds().MarkFailed(ctx, refund.RefundNo, input.FailReason, input.Now)
		return err
	})
	if err != nil {
		return "", err
	}
	return refund.OrderNo, nil
}

// toAccountRecord 将主库 Ent 支付账号实体映射为 common 服务纯领域记录。
func toAccountRecord(row *defaultent.PaymentAccount) *commonmodel.AccountRecord {
	if row == nil {
		return nil
	}
	return &commonmodel.AccountRecord{
		ID:        row.ID,
		Provider:  row.Provider,
		Code:      row.Code,
		MchID:     row.MchID,
		AppID:     row.AppID,
		SignMode:  row.SignMode,
		IsSandbox: row.IsSandbox,
		Status:    row.Status,
		Config:    row.Config,
		UpdatedAt: row.UpdatedAt,
	}
}

// ProviderSet 暴露 common 服务仓储层 Wire 依赖注入集合。
var ProviderSet = wire.NewSet(NewWebhookRepository)
