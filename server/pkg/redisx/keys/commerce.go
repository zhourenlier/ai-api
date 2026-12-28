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
