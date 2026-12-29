package alipay

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	sdk "github.com/smartwalle/alipay/v3"
	sharedmodel "project.com/model"
	"project.com/pkg/paygateway"
)

const (
	paySafeLeadWindow = 5 * time.Minute
	alipayRPCTimeout  = 8 * time.Second
)

// withAlipayTimeout 为支付宝远程网络调用派生硬超时上下文，防止网关抖动拖挂业务协程。
func withAlipayTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, alipayRPCTimeout)
}

// Gateway 实现支付宝支付与退款通道策略（PayChannelAlipay=3），支持 4 种端形态与双签名模式。
type Gateway struct {
	cache *ClientCache
}

// NewGateway 构造支付宝网关驱动实例。
func NewGateway() *Gateway {
	return &Gateway{cache: NewClientCache()}
}

// Channel 返回支付宝对应的共享支付通道枚举值。
func (g *Gateway) Channel() int {
	return sharedmodel.PayChannelAlipay
}

// ExternalOrderNo 为支付宝生成防关单重拉冲突的商户订单号（seq<=0 用原单号，否则追加 A{seq}）。
func (g *Gateway) ExternalOrderNo(orderNo string, seq int) string {
	base := strings.TrimSpace(orderNo)
	if seq <= 0 {
		return base
	}
	return fmt.Sprintf("%sA%d", base, seq)
}

// InternalOrderNo 从支付宝返回的 out_trade_no 还原主业务订单号（自动剥离末尾 A{数字} 重拉后缀）。
func (g *Gateway) InternalOrderNo(externalNo string) string {
	s := strings.TrimSpace(externalNo)
	idx := strings.LastIndex(s, "A")
	if idx <= 0 || idx >= len(s)-1 {
		return s
	}
	for _, ch := range s[idx+1:] {
		if ch < '0' || ch > '9' {
			return s
		}
	}
	return s[:idx]
}

// EncodeCallbackContext 编码支付宝下单 passback_params 透传参数。
func (g *Gateway) EncodeCallbackContext(productID, accountID int) string {
	return EncodePassback(productID, accountID)
}

// DecodeCallbackContext 解析支付宝回调 passback_params 中的产品 ID 与收单账号 ID。
func (g *Gateway) DecodeCallbackContext(raw string) paygateway.CallbackContext {
	pb := DecodePassback(raw)
	return paygateway.CallbackContext{ProductID: pb.ProductID, AccountID: pb.AccountID}
}

// InitiatePay 按端形态（page / wap / app / qr）构造支付宝下单参数，并强制校验 3 天拉起安全时间窗。
func (g *Gateway) InitiatePay(ctx context.Context, req paygateway.PayRequest) (paygateway.PayIntent, error) {
	if req.PayableCents <= 0 {
		return paygateway.PayIntent{}, fmt.Errorf("%w: alipay requires payable_cents > 0", paygateway.ErrInvalidPayAmount)
	}
	safeExpire, err := resolveSafeExpireAt(req.ExpireAt, time.Now().UTC())
	if err != nil {
		return paygateway.PayIntent{}, err
	}
	client, err := g.cache.GetOrBuild(req.Credentials)
	if err != nil {
		return paygateway.PayIntent{}, err
	}

	tradeType := strings.ToLower(strings.TrimSpace(req.TradeType))
	if tradeType == "" {
		tradeType = sharedmodel.PayTradeTypePage
	}
	outTradeNo := strings.TrimSpace(req.OrderNo)
	if req.Extra != nil {
		if customNo, ok := req.Extra["outTradeNo"].(string); ok && strings.TrimSpace(customNo) != "" {
			outTradeNo = strings.TrimSpace(customNo)
		}
	}
	baseTrade := sdk.Trade{
		Subject:        strings.TrimSpace(req.PlanName),
		OutTradeNo:     outTradeNo,
		TotalAmount:    CentsToYuan(req.PayableCents),
		NotifyURL:      strings.TrimSpace(req.NotifyURL),
		ReturnURL:      strings.TrimSpace(req.ReturnURL),
		PassbackParams: strings.TrimSpace(req.PassbackParams),
		TimeExpire:     FormatTimeExpire(safeExpire),
	}
	if baseTrade.Subject == "" {
		baseTrade.Subject = "订单支付-" + baseTrade.OutTradeNo
	}

	intent := paygateway.PayIntent{
		Channel:      sharedmodel.PayChannelAlipay,
		TradeType:    tradeType,
		ExpireAt:     safeExpire,
		ClientParams: map[string]any{},
		RawPayload:   map[string]any{"tradeType": tradeType, "outTradeNo": baseTrade.OutTradeNo},
	}

	switch tradeType {
	case sharedmodel.PayTradeTypePage:
		param := sdk.TradePagePay{Trade: baseTrade}
		param.ProductCode = "FAST_INSTANT_TRADE_PAY"
		u, genErr := client.TradePagePay(param)
		if genErr != nil {
			return paygateway.PayIntent{}, fmt.Errorf("alipay page pay: %w", genErr)
		}
		intent.PayURL = u.String()
		intent.ClientParams["payUrl"] = intent.PayURL
	case sharedmodel.PayTradeTypeWap:
		param := sdk.TradeWapPay{Trade: baseTrade}
		param.ProductCode = "QUICK_WAP_WAY"
		u, genErr := client.TradeWapPay(param)
		if genErr != nil {
			return paygateway.PayIntent{}, fmt.Errorf("alipay wap pay: %w", genErr)
		}
		intent.PayURL = u.String()
		intent.ClientParams["payUrl"] = intent.PayURL
	case sharedmodel.PayTradeTypeApp:
		param := sdk.TradeAppPay{Trade: baseTrade}
		param.ProductCode = "QUICK_MSECURITY_PAY"
		orderStr, genErr := client.TradeAppPay(param)
		if genErr != nil {
			return paygateway.PayIntent{}, fmt.Errorf("alipay app pay: %w", genErr)
		}
		intent.OrderStr = orderStr
		intent.ClientParams["orderStr"] = orderStr
	case sharedmodel.PayTradeTypeQR:
		param := sdk.TradePreCreate{Trade: baseTrade}
		callCtx, cancel := withAlipayTimeout(ctx)
		defer cancel()
		resp, callErr := client.TradePreCreate(callCtx, param)
		if callErr != nil {
			return paygateway.PayIntent{}, fmt.Errorf("alipay precreate: %w", callErr)
		}
		if !resp.IsSuccess() {
			return paygateway.PayIntent{}, fmt.Errorf("alipay precreate rejected: %s %s", resp.SubCode, resp.SubMsg)
		}
		intent.QRCode = resp.QRCode
		intent.ClientParams["qrCode"] = resp.QRCode
	default:
		return paygateway.PayIntent{}, fmt.Errorf("unsupported alipay trade_type: %s", tradeType)
	}
	return intent, nil
}

// VerifyPayNotify 对支付宝支付异步通知执行 RSA2/证书验签、AppID 与交易状态核验并解析精确分金额。
func (g *Gateway) VerifyPayNotify(ctx context.Context, input paygateway.NotifyInput) (paygateway.VerifiedPayEvent, error) {
	meta, values, err := ParseNotifyMeta(input.Body)
	if err != nil {
		return paygateway.VerifiedPayEvent{}, err
	}
	client, err := g.cache.GetOrBuild(input.Credentials)
	if err != nil {
		return paygateway.VerifiedPayEvent{}, err
	}
	if err = client.VerifySign(ctx, values); err != nil {
		return paygateway.VerifiedPayEvent{}, fmt.Errorf("alipay verify sign failed: %w", err)
	}
	if meta.AppID != strings.TrimSpace(input.Credentials.AppID) {
		return paygateway.VerifiedPayEvent{}, fmt.Errorf("alipay app_id mismatch: got=%s want=%s", meta.AppID, input.Credentials.AppID)
	}
	switch meta.TradeStatus {
	case "TRADE_SUCCESS", "TRADE_FINISHED":
	case "WAIT_BUYER_PAY":
		return paygateway.VerifiedPayEvent{}, paygateway.ErrNotifyIgnored
	default:
		return paygateway.VerifiedPayEvent{}, fmt.Errorf("%w: trade_status=%s", paygateway.ErrNotifyIgnored, meta.TradeStatus)
	}
	paidCents, err := YuanToCents(values.Get("total_amount"))
	if err != nil {
		return paygateway.VerifiedPayEvent{}, err
	}
	paidAt := ParseAlipayTime(values.Get("gmt_payment"))
	mchID := strings.TrimSpace(values.Get("seller_id"))
	if mchID == "" {
		mchID = strings.TrimSpace(input.Credentials.MchID)
	}
	return paygateway.VerifiedPayEvent{
		Channel:        sharedmodel.PayChannelAlipay,
		AccountID:      input.Credentials.AccountID,
		OrderNo:        g.InternalOrderNo(meta.OutTradeNo),
		OutTradeNo:     strings.TrimSpace(meta.OutTradeNo),
		MchID:          mchID,
		ChannelTradeNo: meta.TradeNo,
		PaidCents:      paidCents,
		PaidAt:         paidAt,
		PassbackParams: meta.PassbackParams,
		RawPayload:     valuesToMap(values),
	}, nil
}

// QueryPay 主动调用 alipay.trade.query 查询订单支付结果，仅当交易成功时返回标准支付事实。
func (g *Gateway) QueryPay(ctx context.Context, req paygateway.QueryPayRequest) (paygateway.VerifiedPayEvent, error) {
	client, err := g.cache.GetOrBuild(req.Credentials)
	if err != nil {
		return paygateway.VerifiedPayEvent{}, err
	}
	callCtx, cancel := withAlipayTimeout(ctx)
	defer cancel()
	resp, err := client.TradeQuery(callCtx, sdk.TradeQuery{
		OutTradeNo: strings.TrimSpace(req.OrderNo),
		TradeNo:    strings.TrimSpace(req.ChannelTradeNo),
	})
	if err != nil {
		return paygateway.VerifiedPayEvent{}, fmt.Errorf("alipay trade query: %w", err)
	}
	if !resp.IsSuccess() {
		return paygateway.VerifiedPayEvent{}, paygateway.ErrOrderNotPaid
	}
	if resp.TradeStatus != sdk.TradeStatusSuccess && resp.TradeStatus != sdk.TradeStatusFinished {
		return paygateway.VerifiedPayEvent{}, paygateway.ErrOrderNotPaid
	}
	paidCents, err := YuanToCents(resp.TotalAmount)
	if err != nil {
		return paygateway.VerifiedPayEvent{}, err
	}
	return paygateway.VerifiedPayEvent{
		Channel:        sharedmodel.PayChannelAlipay,
		AccountID:      req.Credentials.AccountID,
		OrderNo:        g.InternalOrderNo(resp.OutTradeNo),
		OutTradeNo:     strings.TrimSpace(resp.OutTradeNo),
		MchID:          strings.TrimSpace(req.Credentials.MchID),
		ChannelTradeNo: resp.TradeNo,
		PaidCents:      paidCents,
		PaidAt:         ParseAlipayTime(resp.SendPayDate),
		RawPayload: map[string]any{
			"source":       "alipay.trade.query",
			"trade_status": string(resp.TradeStatus),
			"trade_no":     resp.TradeNo,
			"out_trade_no": resp.OutTradeNo,
			"total_amount": resp.TotalAmount,
		},
	}, nil
}

// ClosePay 主动调用 alipay.trade.close 关闭支付宝侧未支付交易（交易不存在或已关闭时视为幂等成功）。
func (g *Gateway) ClosePay(ctx context.Context, req paygateway.ClosePayRequest) error {
	client, err := g.cache.GetOrBuild(req.Credentials)
	if err != nil {
		return err
	}
	callCtx, cancel := withAlipayTimeout(ctx)
	defer cancel()
	resp, err := client.TradeClose(callCtx, sdk.TradeClose{
		OutTradeNo: strings.TrimSpace(req.OrderNo),
	})
	if err != nil {
		return err
	}
	if resp.IsSuccess() || resp.SubCode == "ACQ.TRADE_NOT_EXIST" || resp.SubCode == "ACQ.TRADE_STATUS_ERROR" {
		return nil
	}
	return fmt.Errorf("alipay trade close failed: %s %s", resp.SubCode, resp.SubMsg)
}

// InitiateRefund 调用 alipay.trade.refund 发起支付宝原路退款，通过 fund_change == "Y" 判断是否同步到账。
func (g *Gateway) InitiateRefund(ctx context.Context, req paygateway.RefundRequest) (paygateway.RefundResult, error) {
	if req.RefundCents <= 0 {
		return paygateway.RefundResult{}, fmt.Errorf("%w: alipay refund requires refund_cents > 0", paygateway.ErrInvalidPayAmount)
	}
	client, err := g.cache.GetOrBuild(req.Credentials)
	if err != nil {
		return paygateway.RefundResult{}, err
	}
	callCtx, cancel := withAlipayTimeout(ctx)
	defer cancel()
	resp, err := client.TradeRefund(callCtx, sdk.TradeRefund{
		OutTradeNo:   strings.TrimSpace(req.OrderNo),
		TradeNo:      strings.TrimSpace(req.ChannelTradeNo),
		RefundAmount: CentsToYuan(req.RefundCents),
		RefundReason: strings.TrimSpace(req.Reason),
		OutRequestNo: strings.TrimSpace(req.RefundNo),
	})
	if err != nil {
		return paygateway.RefundResult{}, fmt.Errorf("alipay trade refund: %w", err)
	}
	if !resp.IsSuccess() {
		return paygateway.RefundResult{}, fmt.Errorf("alipay refund rejected: %s %s", resp.SubCode, resp.SubMsg)
	}
	succeeded := strings.EqualFold(strings.TrimSpace(resp.FundChange), "Y")
	return paygateway.RefundResult{
		Channel:         sharedmodel.PayChannelAlipay,
		Succeeded:       succeeded,
		ChannelRefundNo: resp.TradeNo,
		RefundedAt:      time.Now().UTC(),
		RawPayload: map[string]any{
			"source":       "alipay.trade.refund",
			"trade_no":     resp.TradeNo,
			"refund_fee":   resp.RefundFee,
			"fund_change":  resp.FundChange,
			"out_trade_no": resp.OutTradeNo,
		},
	}, nil
}

// VerifyRefundNotify 验签并解析支付宝退款引发的 TRADE_CLOSED + refund_fee 异步通知。
func (g *Gateway) VerifyRefundNotify(ctx context.Context, input paygateway.NotifyInput) (paygateway.VerifiedRefundEvent, error) {
	meta, values, err := ParseNotifyMeta(input.Body)
	if err != nil {
		return paygateway.VerifiedRefundEvent{}, err
	}
	client, err := g.cache.GetOrBuild(input.Credentials)
	if err != nil {
		return paygateway.VerifiedRefundEvent{}, err
	}
	if err = client.VerifySign(ctx, values); err != nil {
		return paygateway.VerifiedRefundEvent{}, fmt.Errorf("alipay verify refund sign failed: %w", err)
	}
	if meta.AppID != strings.TrimSpace(input.Credentials.AppID) {
		return paygateway.VerifiedRefundEvent{}, fmt.Errorf("alipay app_id mismatch: got=%s want=%s", meta.AppID, input.Credentials.AppID)
	}
	if meta.RefundFee == "" {
		return paygateway.VerifiedRefundEvent{}, paygateway.ErrNotifyIgnored
	}
	refundCents, err := YuanToCents(meta.RefundFee)
	if err != nil || refundCents <= 0 {
		return paygateway.VerifiedRefundEvent{}, paygateway.ErrNotifyIgnored
	}
	return paygateway.VerifiedRefundEvent{
		Channel:         sharedmodel.PayChannelAlipay,
		AccountID:       input.Credentials.AccountID,
		RefundNo:        meta.OutBizNo,
		OrderNo:         g.InternalOrderNo(meta.OutTradeNo),
		ChannelRefundNo: meta.TradeNo,
		RefundCents:     refundCents,
		RefundedAt:      ParseAlipayTime(values.Get("gmt_refund")),
		PassbackParams:  meta.PassbackParams,
		RawPayload:      valuesToMap(values),
	}, nil
}

// QueryRefund 调用 alipay.trade.fastpay.refund.query 主动核查退款中订单是否已退款成功。
func (g *Gateway) QueryRefund(ctx context.Context, req paygateway.QueryRefundRequest) (paygateway.VerifiedRefundEvent, error) {
	client, err := g.cache.GetOrBuild(req.Credentials)
	if err != nil {
		return paygateway.VerifiedRefundEvent{}, err
	}
	callCtx, cancel := withAlipayTimeout(ctx)
	defer cancel()
	resp, err := client.TradeFastPayRefundQuery(callCtx, sdk.TradeFastPayRefundQuery{
		OutTradeNo:   strings.TrimSpace(req.OrderNo),
		OutRequestNo: strings.TrimSpace(req.RefundNo),
	})
	if err != nil {
		return paygateway.VerifiedRefundEvent{}, fmt.Errorf("alipay refund query: %w", err)
	}
	if !resp.IsSuccess() || strings.TrimSpace(resp.RefundAmount) == "" {
		return paygateway.VerifiedRefundEvent{}, paygateway.ErrRefundNotFinished
	}
	if resp.RefundStatus != "" && !strings.EqualFold(resp.RefundStatus, "REFUND_SUCCESS") {
		return paygateway.VerifiedRefundEvent{}, paygateway.ErrRefundNotFinished
	}
	refundCents, err := YuanToCents(resp.RefundAmount)
	if err != nil || refundCents <= 0 {
		return paygateway.VerifiedRefundEvent{}, paygateway.ErrRefundNotFinished
	}
	return paygateway.VerifiedRefundEvent{
		Channel:         sharedmodel.PayChannelAlipay,
		AccountID:       req.Credentials.AccountID,
		RefundNo:        resp.OutRequestNo,
		OrderNo:         g.InternalOrderNo(resp.OutTradeNo),
		ChannelRefundNo: resp.TradeNo,
		RefundCents:     refundCents,
		RefundedAt:      time.Now().UTC(),
		RawPayload: map[string]any{
			"source":         "alipay.trade.fastpay.refund.query",
			"trade_no":       resp.TradeNo,
			"refund_amount":  resp.RefundAmount,
			"refund_status":  resp.RefundStatus,
			"out_request_no": resp.OutRequestNo,
		},
	}, nil
}

// resolveSafeExpireAt 计算支付宝安全关单截止时间（temp_orders.expire_at - 5m），不足 5 分钟时拒绝拉起。
func resolveSafeExpireAt(orderExpireAt, now time.Time) (time.Time, error) {
	if orderExpireAt.IsZero() {
		return now.Add(30 * time.Minute), nil
	}
	safe := orderExpireAt.Add(-paySafeLeadWindow)
	if !safe.After(now) {
		return time.Time{}, errors.Join(paygateway.ErrPayWindowExpired, errors.New("less than 5 minutes before temp order expiry"))
	}
	return safe, nil
}
