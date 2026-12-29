// Package paygateway 提供厂商无关的统一支付与退款通道策略抽象及路由器，解耦订单状态机与具体收单渠道实现。
package paygateway

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	sharedmodel "project.com/model"
)

var (
	// ErrChannelNotSupported 表示目标支付通道尚未在策略路由器中注册实现。
	ErrChannelNotSupported = errors.New("payment channel not supported")
	// ErrInvalidPayAmount 表示当前请求金额不符合目标支付通道的收款约束（如免付通道要求应付金额为 0）。
	ErrInvalidPayAmount = errors.New("invalid payable amount for payment channel")
	// ErrPayWindowExpired 表示订单已超过可拉起支付的安全时间窗（如距离临时单清理不足 5 分钟）。
	ErrPayWindowExpired = errors.New("order payment window expired")
	// ErrNotifyIgnored 表示回调验签通过但属于无需业务入账的中间状态（如 WAIT_BUYER_PAY）。
	ErrNotifyIgnored = errors.New("payment notify ignored")
	// ErrOrderNotPaid 表示主动向三方网关查单后该笔订单尚未支付成功。
	ErrOrderNotPaid = errors.New("order not paid yet")
	// ErrRefundNotFinished 表示主动向三方网关查询退款后尚未最终完成。
	ErrRefundNotFinished = errors.New("refund not finished yet")
	// ErrRefundFailed 表示三方网关已确认该笔退款永久失败或关闭（如微信 CLOSED / ABNORMAL），可回滚后重退。
	ErrRefundFailed = errors.New("refund failed permanently at gateway")
)

// AlipayCredentials 封装支付宝渠道解密后的公钥或证书链凭证。
type AlipayCredentials struct {
	PublicKey  string
	AppCert    string
	PublicCert string
	RootCert   string
}

// WechatCredentials 封装微信支付 APIv3 解密后的密钥、证书、多端 AppID 与可选 OAuth Secret。
type WechatCredentials struct {
	APIV3Key      string
	SerialNo      string
	PublicKeyID   string
	PublicKey     string
	PlatformCert  string
	MPSecret      string
	MiniAppSecret string
	AppIDs        sharedmodel.PaymentAccountWechatAppIDs
}

// AccountCredentials 描述解密后的单个第三方收单账号运行时凭证（公共元数据 + 按渠道隔离的子凭证结构）。
type AccountCredentials struct {
	AccountID         int
	Code              string
	Provider          int
	MchID             string
	AppID             string
	SignMode          int
	IsSandbox         bool
	PrivateKey        string
	NotifyURLOverride string
	UpdatedAt         time.Time
	Alipay            *AlipayCredentials
	Wechat            *WechatCredentials
}

// CallbackContext 描述下单透传给第三方支付网关并在异步回调中原样回传的产品与账号定位上下文。
type CallbackContext struct {
	ProductID int
	AccountID int
}

// PayRequest 描述向指定支付通道发起下单/收款所需的统一业务入参。
type PayRequest struct {
	OrderNo        string
	UserID         int
	PlanName       string
	Currency       string
	PayableCents   int64
	TradeType      string
	NotifyURL      string
	ReturnURL      string
	ExpireAt       time.Time
	PassbackParams string
	OAuthCode      string
	OpenID         string
	ClientIP       string
	PaymentConfig  sharedmodel.PlanPaymentConfig
	Credentials    *AccountCredentials
	Extra          map[string]any
}

// PayIntent 描述支付通道返回的收单结果（同步通道直接标记 Paid=true，异步通道返回唤起参数）。
type PayIntent struct {
	Channel        int
	TradeType      string
	Paid           bool
	ChannelTradeNo string
	PaidAt         time.Time
	PayURL         string
	QRCode         string
	OrderStr       string
	JSAPIParams    map[string]any
	ExpireAt       time.Time
	ClientParams   map[string]any
	RawPayload     map[string]any
}

// NotifyInput 描述外部支付或退款异步回调的原始 HTTP 请求报文与收单账号凭证。
type NotifyInput struct {
	Headers     map[string]string
	Body        []byte
	Credentials *AccountCredentials
}

// VerifiedPayEvent 描述通过三方通道验签或主动查单确认的标准支付成功事实。
type VerifiedPayEvent struct {
	Channel        int
	AccountID      int
	OrderNo        string
	OutTradeNo     string
	MchID          string
	ChannelTradeNo string
	PaidCents      int64
	PaidAt         time.Time
	PassbackParams string
	RawPayload     map[string]any
}

// QueryPayRequest 描述主动向第三方支付网关查单的标准入参。
type QueryPayRequest struct {
	OrderNo        string
	ChannelTradeNo string
	Credentials    *AccountCredentials
}

// ClosePayRequest 描述主动关闭第三方支付网关未付交易的标准入参。
type ClosePayRequest struct {
	OrderNo     string
	Credentials *AccountCredentials
}

// RefundRequest 描述向指定支付通道发起退款所需的统一业务入参。
type RefundRequest struct {
	RefundNo       string
	OrderNo        string
	ChannelTradeNo string
	RefundCents    int64
	TotalCents     int64
	Reason         string
	NotifyURL      string
	PaymentConfig  sharedmodel.PlanPaymentConfig
	Credentials    *AccountCredentials
}

// RefundResult 描述支付通道返回的退款受理或完成结果。
type RefundResult struct {
	Channel         int
	Succeeded       bool
	ChannelRefundNo string
	RefundedAt      time.Time
	RawPayload      map[string]any
}

// QueryRefundRequest 描述主动向第三方支付网关查询退款进度的标准入参。
type QueryRefundRequest struct {
	RefundNo    string
	OrderNo     string
	Credentials *AccountCredentials
}

// VerifiedRefundEvent 描述通过三方通道验签或主动查单确认的标准退款结果事实（含终态失败回滚标识）。
type VerifiedRefundEvent struct {
	Channel         int
	AccountID       int
	RefundNo        string
	OrderNo         string
	ChannelRefundNo string
	RefundCents     int64
	RefundedAt      time.Time
	Failed          bool
	FailReason      string
	PassbackParams  string
	RawPayload      map[string]any
}

// Gateway 定义单个支付/退款渠道必须实现的统一策略接口（覆盖下单、单号与透传编解码、回调验签、查单、关单与退款）。
type Gateway interface {
	Channel() int
	ExternalOrderNo(orderNo string, seq int) string
	InternalOrderNo(externalNo string) string
	EncodeCallbackContext(productID, accountID int) string
	DecodeCallbackContext(raw string) CallbackContext
	InitiatePay(ctx context.Context, req PayRequest) (PayIntent, error)
	VerifyPayNotify(ctx context.Context, input NotifyInput) (VerifiedPayEvent, error)
	QueryPay(ctx context.Context, req QueryPayRequest) (VerifiedPayEvent, error)
	ClosePay(ctx context.Context, req ClosePayRequest) error
	InitiateRefund(ctx context.Context, req RefundRequest) (RefundResult, error)
	VerifyRefundNotify(ctx context.Context, input NotifyInput) (VerifiedRefundEvent, error)
	QueryRefund(ctx context.Context, req QueryRefundRequest) (VerifiedRefundEvent, error)
}

// RenderNotifyURL 统一渲染支付与退款回调 URL 模板（先替换全局 url_vars，再替换运行时占位符，确保无多余尾斜杠）。
func RenderNotifyURL(urlVars map[string]string, tpl string, runtimeVars map[string]string) string {
	out := strings.TrimSpace(tpl)
	if out == "" {
		return ""
	}
	defaults := map[string]string{
		"api_url":    "http://127.0.0.1:8000",
		"common_url": "http://127.0.0.1:8002",
	}
	for k, v := range urlVars {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			defaults[k] = strings.TrimRight(trimmed, "/")
		}
	}
	for k, v := range defaults {
		out = strings.ReplaceAll(out, "{"+k+"}", strings.TrimRight(v, "/"))
	}
	for k, v := range runtimeVars {
		out = strings.ReplaceAll(out, "{"+k+"}", strings.TrimSpace(v))
	}
	return out
}

// Registry 按整数支付通道枚举管理与路由全部已注册的 Gateway 策略实现（并发只读安全）。
type Registry struct {
	mu       sync.RWMutex
	gateways map[int]Gateway
}

// NewRegistry 创建支付通道策略路由器并注册初始通道列表。
func NewRegistry(initial ...Gateway) *Registry {
	reg := &Registry{gateways: make(map[int]Gateway, len(initial))}
	for _, gw := range initial {
		if gw != nil {
			reg.Register(gw)
		}
	}
	return reg
}

// Register 注册或覆盖指定支付通道的策略实现。
func (r *Registry) Register(gw Gateway) {
	if gw == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gateways[gw.Channel()] = gw
}

// Get 按支付通道枚举获取对应策略实现，未注册时返回 ErrChannelNotSupported。
func (r *Registry) Get(channel int) (Gateway, error) {
	r.mu.RLock()
	gw, ok := r.gateways[channel]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: channel=%d", ErrChannelNotSupported, channel)
	}
	return gw, nil
}
