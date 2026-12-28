// Package product 负责产品子库的 Ent 数据访问、多库连接池复用、受控建库与结构迁移。
package product

import (
	"context"
	stdsql "database/sql"

	"project.com/data/product/coupon"
	"project.com/data/product/ent"
	"project.com/data/product/membership"
	"project.com/data/product/order"
	sharedmodel "project.com/model"
)

// ProductSchemaVersion 标识当前产品子库公共表结构的基准版本号，复用共享 model 真相源。
const ProductSchemaVersion = sharedmodel.ProductSchemaVersion

// ProductData 封装单个产品子库的 Ent 客户端、底层连接池及表级 Provider 访问入口。
type ProductData struct {
	productID int
	client    *ent.Client
	sqlDB     *stdsql.DB
}

// NewProductData 基于已打开的 Ent 客户端与连接池构建单产品数据访问对象。
func NewProductData(productID int, client *ent.Client, sqlDB *stdsql.DB) *ProductData {
	return &ProductData{productID: productID, client: client, sqlDB: sqlDB}
}

// ProductID 返回当前连接绑定的整数产品主键。
func (d *ProductData) ProductID() int {
	return d.productID
}

// SQLDB 返回当前产品子库底层连接池，供分批清理等原生 SQL 操作使用。
func (d *ProductData) SQLDB() *stdsql.DB {
	return d.sqlDB
}

// SettleTempOrder 在单个数据库事务内将临时订单原子转正为正式订单，并显式识别同渠道幂等与跨渠道重复付款。
func (d *ProductData) SettleTempOrder(ctx context.Context, input order.SettleTempOrderInput) (*order.SettleTempOrderResult, error) {
	var result *order.SettleTempOrderResult
	err := d.WithTx(ctx, func(tx *ProductData) error {
		var settleErr error
		result, settleErr = order.SettleTempOrderTx(ctx, tx.client, tx.sqlDB, input)
		return settleErr
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// Users 返回当前产品子库 users 表级 Provider。
func (d *ProductData) Users() *UserProvider {
	return &UserProvider{client: d.client}
}

// Settings 返回当前产品子库 settings 产品级配置表级 Provider。
func (d *ProductData) Settings() *SettingProvider {
	return &SettingProvider{client: d.client}
}

// UserOperationLogs 返回当前产品子库 user_operation_logs 操作日志表级 Provider。
func (d *ProductData) UserOperationLogs() *UserOperationLogProvider {
	return &UserOperationLogProvider{client: d.client}
}

// UserSessions 返回当前产品子库 user_sessions 登录会话表级 Provider。
func (d *ProductData) UserSessions() *UserSessionProvider {
	return &UserSessionProvider{client: d.client, sqlDB: d.sqlDB}
}

// UserOAuthBindings 返回当前产品子库 user_oauth_bindings 第三方绑定表级 Provider。
func (d *ProductData) UserOAuthBindings() *UserOAuthBindingProvider {
	return &UserOAuthBindingProvider{client: d.client}
}

// ProcessedMessages 返回当前产品子库 processed_messages 幂等表级 Provider。
func (d *ProductData) ProcessedMessages() *ProcessedMessageProvider {
	return &ProcessedMessageProvider{client: d.client}
}

// Sources 返回当前产品子库 sources 推广渠道表级 Provider。
func (d *ProductData) Sources() *SourceProvider {
	return &SourceProvider{client: d.client}
}

// SourceEventLogs 返回当前产品子库 source_event_logs 设备事件明细表级 Provider。
func (d *ProductData) SourceEventLogs() *SourceEventLogProvider {
	return &SourceEventLogProvider{client: d.client, sqlDB: d.sqlDB}
}

// SourceDailyStats 返回当前产品子库 source_daily_stats 每日渠道事件汇总表级 Provider。
func (d *ProductData) SourceDailyStats() *SourceDailyStatProvider {
	return &SourceDailyStatProvider{client: d.client, sqlDB: d.sqlDB}
}

// Plans 返回当前产品子库 plans 多类型套餐表级 Provider。
func (d *ProductData) Plans() *PlanProvider {
	return &PlanProvider{client: d.client}
}

// Coupons 返回当前产品子库 coupons 优惠券模板表级 Provider。
func (d *ProductData) Coupons() *coupon.CouponProvider {
	return coupon.NewCouponProvider(d.client, d.sqlDB)
}

// UserCoupons 返回当前产品子库 user_coupons 我的优惠券表级 Provider。
func (d *ProductData) UserCoupons() *coupon.UserCouponProvider {
	return coupon.NewUserCouponProvider(d.client)
}

// CouponUsages 返回当前产品子库 coupon_usages 优惠券使用记录表级 Provider。
func (d *ProductData) CouponUsages() *coupon.CouponUsageProvider {
	return coupon.NewCouponUsageProvider(d.client)
}

// UserMemberships 返回当前产品子库 user_memberships 用户会员实时状态表级 Provider。
func (d *ProductData) UserMemberships() *membership.UserMembershipProvider {
	return membership.NewUserMembershipProvider(d.client)
}

// MembershipGrants 返回当前产品子库 membership_grants 会员版本授权账本表级 Provider。
func (d *ProductData) MembershipGrants() *membership.MembershipGrantProvider {
	return membership.NewMembershipGrantProvider(d.client)
}

// TempOrders 返回当前产品子库 temp_orders 未支付临时订单表级 Provider。
func (d *ProductData) TempOrders() *order.TempOrderProvider {
	return order.NewTempOrderProvider(d.client, d.sqlDB)
}

// Orders 返回当前产品子库 orders 已支付正式订单表级 Provider。
func (d *ProductData) Orders() *order.OrderProvider {
	return order.NewOrderProvider(d.client)
}

// OrderExtras 返回当前产品子库 order_extras 正式订单归因与原始报文表级 Provider。
func (d *ProductData) OrderExtras() *order.OrderExtraProvider {
	return order.NewOrderExtraProvider(d.client)
}

// OrderRefunds 返回当前产品子库 order_refunds 订单退款记录表级 Provider。
func (d *ProductData) OrderRefunds() *order.OrderRefundProvider {
	return order.NewOrderRefundProvider(d.client)
}

// OrderCallbacks 返回当前产品子库 order_callbacks 订单异步回调通知表级 Provider。
func (d *ProductData) OrderCallbacks() *order.OrderCallbackProvider {
	return order.NewOrderCallbackProvider(d.client)
}

// WithTx 在当前产品子库的单一事务内执行多步读写操作，回调失败自动回滚。
func (d *ProductData) WithTx(ctx context.Context, fn func(*ProductData) error) error {
	tx, err := d.client.Tx(ctx)
	if err != nil {
		return err
	}
	if err := fn(&ProductData{productID: d.productID, client: tx.Client(), sqlDB: d.sqlDB}); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Close 关闭当前产品子库 Ent 客户端与底层连接池。
func (d *ProductData) Close() error {
	if d == nil || d.client == nil {
		return nil
	}
	return d.client.Close()
}
