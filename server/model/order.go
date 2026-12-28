package model

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const (
	// PayChannelCoupon 表示优惠券全额抵扣或 0 元免付通道。
	PayChannelCoupon = 1
	// PayChannelWechat 表示微信支付通道（预留）。
	PayChannelWechat = 2
	// PayChannelAlipay 表示支付宝支付通道（预留）。
	PayChannelAlipay = 3
	// PayChannelAppleIAP 表示 Apple IAP 内购通道（预留）。
	PayChannelAppleIAP = 4

	// OrderPayStatusPaid 表示正式订单已支付成功。
	OrderPayStatusPaid = 1
	// OrderPayStatusRefunding 表示正式订单处于退款处理中。
	OrderPayStatusRefunding = 2
	// OrderPayStatusRefunded 表示正式订单已完成退款。
	OrderPayStatusRefunded = 3

	// OrderFulfillStatusPending 表示支付成功后等待 Worker 队列异步发放权益。
	OrderFulfillStatusPending = 1
	// OrderFulfillStatusFulfilled 表示 Worker 队列已完成权益履约。
	OrderFulfillStatusFulfilled = 2
	// OrderFulfillStatusRevoked 表示订单退款后 Worker 队列已完成权益回收与退券。
	OrderFulfillStatusRevoked = 3
	// OrderFulfillStatusFailed 表示异步队列履约异常，需人工排查或重推补偿。
	OrderFulfillStatusFailed = 4

	// OrderRefundStatusProcessing 表示退款已受理，等待异步队列完成退券与权益回收。
	OrderRefundStatusProcessing = 1
	// OrderRefundStatusSucceeded 表示退款及队列退券、会员权益回收已全部完成。
	OrderRefundStatusSucceeded = 2
	// OrderRefundStatusFailed 表示退款失败。
	OrderRefundStatusFailed = 3

	// OrderCallbackEventPaid 表示向业务子系统推送的支付成功回调事件。
	OrderCallbackEventPaid = 1
	// OrderCallbackEventRefunded 表示向业务子系统推送的退款成功回调事件。
	OrderCallbackEventRefunded = 2

	// OrderCallbackStatusPending 表示回调通知已创建待首次发送。
	OrderCallbackStatusPending = 0
	// OrderCallbackStatusSucceeded 表示回调通知已收到目标地址明确成功响应。
	OrderCallbackStatusSucceeded = 1
	// OrderCallbackStatusRetrying 表示回调失败正在等待阶梯延迟重试。
	OrderCallbackStatusRetrying = 2
	// OrderCallbackStatusFailed 表示回调已达重试上限并最终失败。
	OrderCallbackStatusFailed = 3

	// TempOrderDefaultTTL 表示未支付临时订单默认留存有效期（3 天，过期后由 Worker 自动清理且不退券）。
	TempOrderDefaultTTL = 72 * time.Hour
	// OrderMaxParamsBytes 表示 orders.params 动态扩展字段的 JSON 序列化体积上限（16KB）。
	OrderMaxParamsBytes = 16 * 1024
	// OrderCallbackDefaultMaxRetries 表示子系统异步 HTTP 回调默认最大重试次数。
	OrderCallbackDefaultMaxRetries = 5
)

var (
	payChannelLabels = map[int]string{
		PayChannelCoupon:   "优惠券/0元免付",
		PayChannelWechat:   "微信支付",
		PayChannelAlipay:   "支付宝",
		PayChannelAppleIAP: "Apple IAP",
	}
	orderPayStatusLabels = map[int]string{
		OrderPayStatusPaid:      "已支付",
		OrderPayStatusRefunding: "退款中",
		OrderPayStatusRefunded:  "已退款",
	}
	orderFulfillStatusLabels = map[int]string{
		OrderFulfillStatusPending:   "待履约",
		OrderFulfillStatusFulfilled: "已履约",
		OrderFulfillStatusRevoked:   "已回收",
		OrderFulfillStatusFailed:    "履约异常",
	}
	orderCallbackEventNames = map[int]string{
		OrderCallbackEventPaid:     "order.paid",
		OrderCallbackEventRefunded: "order.refunded",
	}
	orderCallbackStatusLabels = map[int]string{
		OrderCallbackStatusPending:   "待发送",
		OrderCallbackStatusSucceeded: "回调成功",
		OrderCallbackStatusRetrying:  "重试中",
		OrderCallbackStatusFailed:    "最终失败",
	}
)

// OrderPlanSnapshot 描述下单瞬间固化于订单表中的单套餐契约快照（含支付配置与权益信息）。
type OrderPlanSnapshot struct {
	PlanID           int               `json:"plan_id"`
	PlanType         int               `json:"plan_type"`
	Code             string            `json:"code"`
	Name             string            `json:"name"`
	Currency         string            `json:"currency"`
	PriceCents       int64             `json:"price_cents"`
	AllowCustomPrice bool              `json:"allow_custom_price"`
	PaymentConfig    PlanPaymentConfig `json:"payment_config"`
	PlanInfo         map[string]any    `json:"plan_info"`
}

// PayChannelLabel 返回支付通道枚举对应的中文展示名称。
func PayChannelLabel(channel int) string {
	if label, ok := payChannelLabels[channel]; ok {
		return label
	}
	return "未知渠道"
}

// OrderPayStatusLabel 返回订单支付状态对应的中文展示名称。
func OrderPayStatusLabel(status int) string {
	if label, ok := orderPayStatusLabels[status]; ok {
		return label
	}
	return "未知状态"
}

// OrderFulfillStatusLabel 返回订单异步履约状态对应的中文展示名称。
func OrderFulfillStatusLabel(status int) string {
	if label, ok := orderFulfillStatusLabels[status]; ok {
		return label
	}
	return "未知状态"
}

// OrderCallbackEventName 返回回调事件类型枚举对应的标准外部事件语义名（order.paid / order.refunded）。
func OrderCallbackEventName(eventType int) string {
	if name, ok := orderCallbackEventNames[eventType]; ok {
		return name
	}
	return "order.unknown"
}

// OrderCallbackStatusLabel 返回回调通知状态对应的中文展示名称。
func OrderCallbackStatusLabel(status int) string {
	if label, ok := orderCallbackStatusLabels[status]; ok {
		return label
	}
	return "未知状态"
}

// NormalizeOrderParams 归一化订单动态扩展参数（nil 转空对象）并强制校验序列化体积不超过 16KB。
func NormalizeOrderParams(params map[string]any) (map[string]any, error) {
	if params == nil {
		return map[string]any{}, nil
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, errors.New("order params must be a valid json object")
	}
	if len(raw) > OrderMaxParamsBytes {
		return nil, errors.New("order params payload exceeds 16KB limit")
	}
	return params, nil
}

// MergeOrderParams 将增量扩展数据集（如子系统回调响应回传数据）合并入现有订单 params，并强制校验合并后体积不超过 16KB。
func MergeOrderParams(existing, incoming map[string]any) (map[string]any, error) {
	merged := make(map[string]any, len(existing)+len(incoming))
	for k, v := range existing {
		merged[k] = v
	}
	for k, v := range incoming {
		merged[k] = v
	}
	return NormalizeOrderParams(merged)
}

// GenerateOrderNo 生成带时间可读性与密码学随机后缀的全局唯一订单号（格式 ORD + YYYYMMDDHHMMSS + 10位大写十六进制，总长 27 字符）。
func GenerateOrderNo(now time.Time) string {
	return generatePrefixedBizNo("ORD", now)
}

// GenerateRefundNo 生成带时间可读性与密码学随机后缀的全局唯一退款单号（格式 RFD + YYYYMMDDHHMMSS + 10位大写十六进制，总长 27 字符）。
func GenerateRefundNo(now time.Time) string {
	return generatePrefixedBizNo("RFD", now)
}

// generatePrefixedBizNo 基于当前 UTC 时间与 5 字节加密随机数生成防遍历猜单的业务单号。
func generatePrefixedBizNo(prefix string, now time.Time) string {
	var buf [5]byte
	_, _ = rand.Read(buf[:])
	return fmt.Sprintf("%s%s%X", prefix, now.UTC().Format("20060102150405"), buf[:])
}

// OrderCallbackRetryDelay 根据当前失败次数（1 起）返回阶梯延迟重试间隔（15s / 1m / 5m / 30m / 2h）。
func OrderCallbackRetryDelay(failCount int) time.Duration {
	switch failCount {
	case 1:
		return 15 * time.Second
	case 2:
		return time.Minute
	case 3:
		return 5 * time.Minute
	case 4:
		return 30 * time.Minute
	default:
		return 2 * time.Hour
	}
}
