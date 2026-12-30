package keys

import "fmt"

// UserMembership 构造单个产品下指定用户实时会员状态的 Redis 缓存键。
func UserMembership(productID, userID int) string {
	return fmt.Sprintf("product:%d:membership:user:%d", productID, userID)
}

// OrderCreateIdempotency 构造下单防连点丢券的短期幂等缓存键。
func OrderCreateIdempotency(productID, userID int, clientRequestID string) string {
	return fmt.Sprintf("product:%d:order:idem:%d:%s", productID, userID, clientRequestID)
}

// OrderPayLock 构造单笔订单支付确认防并发重入分布式锁键。
func OrderPayLock(productID int, orderNo string) string {
	return fmt.Sprintf("lock:product:%d:order:pay:%s", productID, orderNo)
}

// OrderRefundLock 构造单笔订单退款防并发重入分布式锁键。
func OrderRefundLock(productID int, orderNo string) string {
	return fmt.Sprintf("lock:product:%d:order:refund:%s", productID, orderNo)
}

// CouponClaimLock 构造单用户领券/兑券防高并发穿透每人限领上限的分布式锁键。
func CouponClaimLock(productID, userID int) string {
	return fmt.Sprintf("lock:product:%d:coupon:claim:%d", productID, userID)
}

// PublicCoupons 构造单个产品下对 C 端公开可领优惠券列表的短 TTL 缓存键。
func PublicCoupons(productID int) string {
	return fmt.Sprintf("product:%d:coupons:public", productID)
}

// PaymentAccountByID 构造主库全局支付账号按整数 ID 查询的共享缓存键。
func PaymentAccountByID(accountID int) string {
	return fmt.Sprintf("master:payment_account:id:%d", accountID)
}

// PaymentAccountByCode 构造主库全局支付账号按唯一编码查询的共享缓存键。
func PaymentAccountByCode(code string) string {
	return fmt.Sprintf("master:payment_account:code:%s", code)
}

// PaymentChannelsSetting 构造单个产品支付渠道配置的共享缓存键。
func PaymentChannelsSetting(productID int) string {
	return fmt.Sprintf("product:%d:setting:payment_channels", productID)
}

// OAuthAppSecretByAppID 构造按平台与 AppID 查询主库 oauth_apps 密钥密文的共享读缓存键。
func OAuthAppSecretByAppID(provider int, appID string) string {
	return fmt.Sprintf("master:oauth_app:secret:%d:%s", provider, appID)
}

// UserPointsSummary 构造单个产品下指定用户实时积分余额汇总的 Redis 缓存键。
func UserPointsSummary(productID, userID int) string {
	return fmt.Sprintf("product:%d:points:summary:%d", productID, userID)
}

// PointsSetting 构造单个产品下活动积分上限与有效天数规则的 Redis 缓存键。
func PointsSetting(productID int) string {
	return fmt.Sprintf("product:%d:setting:points", productID)
}
