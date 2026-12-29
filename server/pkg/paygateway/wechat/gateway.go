package wechat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/paygateway"
)

const (
	payWindowSafetyBuffer = 5 * time.Minute
	wechatNotifyMaxSkew   = 5 * time.Minute
)

// Gateway 实现微信支付 APIv3 统一支付与退款通道（支持 jsapi / h5 / miniapp / app / qr）。
type Gateway struct {
	cache *ClientCache
}

// NewGateway 创建微信支付 APIv3 网关策略实例。
func NewGateway() *Gateway {
	return &Gateway{cache: NewClientCache()}
}

// NewGatewayWithCache 使用自定义客户端缓存创建微信支付网关实例（供单元测试接入桩服务）。
func NewGatewayWithCache(cache *ClientCache) *Gateway {
	if cache == nil {
		cache = NewClientCache()
	}
	return &Gateway{cache: cache}
}

// NewGatewayWithBaseURL 创建微信支付网关实例，允许在非生产环境将网关地址指向本地联调桩服务。
func NewGatewayWithBaseURL(baseURL string) *Gateway {
	cache := NewClientCache()
	if strings.TrimSpace(baseURL) != "" {
		cache.SetBaseURL(baseURL)
	}
	return &Gateway{cache: cache}
}

// Channel 返回微信支付对应的全局通道枚举值（2）。
func (g *Gateway) Channel() int {
	return sharedmodel.PayChannelWechat
}

// ExternalOrderNo 为微信支付生成防 OUT_TRADE_NO_USED 冲突的商户订单号（seq<=0 用原单号，否则追加 W{seq}）。
func (g *Gateway) ExternalOrderNo(orderNo string, seq int) string {
	return EncodeOutTradeNo(orderNo, seq)
}

// InternalOrderNo 从微信返回的 out_trade_no 还原主业务订单号。
func (g *Gateway) InternalOrderNo(externalNo string) string {
	return DecodeOrderNo(externalNo)
}

// EncodeCallbackContext 编码微信下单 attach 透传上下文（<= 128 字节）。
func (g *Gateway) EncodeCallbackContext(productID, accountID int) string {
	return EncodeAttach(productID, accountID)
}

// DecodeCallbackContext 解析微信回调 attach 中的产品 ID 与收单账号 ID。
func (g *Gateway) DecodeCallbackContext(raw string) paygateway.CallbackContext {
	a := DecodeAttach(raw)
	return paygateway.CallbackContext{ProductID: a.ProductID, AccountID: a.AccountID}
}

// InitiatePay 校验 3 天安全拉起窗并根据端形态调用微信 APIv3 统一下单接口，返回前端唤起参数。
func (g *Gateway) InitiatePay(ctx context.Context, req paygateway.PayRequest) (paygateway.PayIntent, error) {
	if req.PayableCents <= 0 {
		return paygateway.PayIntent{}, paygateway.ErrInvalidPayAmount
	}
	if req.Credentials == nil || req.Credentials.Wechat == nil {
		return paygateway.PayIntent{}, errors.New("wechat credentials required")
	}
	now := time.Now().UTC()
	expireAt := req.ExpireAt
	if expireAt.IsZero() {
		expireAt = now.Add(sharedmodel.TempOrderDefaultTTL)
	}
	effectiveExpire := expireAt.Add(-payWindowSafetyBuffer)
	if !effectiveExpire.After(now.Add(time.Minute)) {
		return paygateway.PayIntent{}, paygateway.ErrPayWindowExpired
	}

	tradeType := strings.ToLower(strings.TrimSpace(req.TradeType))
	if !sharedmodel.IsValidWechatTradeType(tradeType) {
		return paygateway.PayIntent{}, fmt.Errorf("unsupported wechat trade_type: %s", tradeType)
	}
	appID := sharedmodel.ResolveWechatAppID(req.Credentials.AppID, req.Credentials.Wechat.AppIDs, tradeType)
	if appID == "" {
		return paygateway.PayIntent{}, errors.New("wechat app_id not configured for trade type " + tradeType)
	}
	outTradeNo := strings.TrimSpace(req.OrderNo)
	if req.Extra != nil {
		if customNo, ok := req.Extra["outTradeNo"].(string); ok && strings.TrimSpace(customNo) != "" {
			outTradeNo = strings.TrimSpace(customNo)
		}
	}
	subject := strings.TrimSpace(req.PlanName)
	if subject == "" {
		subject = "会员套餐订单 " + req.OrderNo
	}
	body := map[string]any{
		"appid":        appID,
		"mchid":        strings.TrimSpace(req.Credentials.MchID),
		"description":  subject,
		"out_trade_no": outTradeNo,
		"time_expire":  effectiveExpire.In(time.FixedZone("Asia/Shanghai", 8*3600)).Format(time.RFC3339),
		"attach":       strings.TrimSpace(req.PassbackParams),
		"notify_url":   strings.TrimSpace(req.NotifyURL),
		"amount": map[string]any{
			"total":    req.PayableCents,
			"currency": "CNY",
		},
	}

	switch tradeType {
	case sharedmodel.PayTradeTypeJSAPI, sharedmodel.PayTradeTypeMiniApp:
		return g.initiateJSAPI(ctx, req, appID, tradeType, effectiveExpire, body)
	case sharedmodel.PayTradeTypeH5:
		return g.initiateH5(ctx, req, effectiveExpire, body)
	case sharedmodel.PayTradeTypeApp:
		return g.initiateApp(ctx, req, appID, effectiveExpire, body)
	case sharedmodel.PayTradeTypeQR:
		return g.initiateNative(ctx, req, effectiveExpire, body)
	default:
		return paygateway.PayIntent{}, fmt.Errorf("unsupported wechat trade_type: %s", tradeType)
	}
}

// initiateJSAPI 调用微信 /v3/pay/transactions/jsapi 并生成前端 WeixinJSBridge / 小程序二次签名参数。
func (g *Gateway) initiateJSAPI(
	ctx context.Context,
	req paygateway.PayRequest,
	appID, tradeType string,
	expireAt time.Time,
	body map[string]any,
) (paygateway.PayIntent, error) {
	openID := strings.TrimSpace(req.OpenID)
	if openID == "" {
		return paygateway.PayIntent{}, errors.New("wechat jsapi/miniapp requires payer openid")
	}
	body["payer"] = map[string]string{"openid": openID}
	var resp struct {
		PrepayID string `json:"prepay_id"`
	}
	if err := g.cache.doJSON(ctx, req.Credentials, http.MethodPost, "/v3/pay/transactions/jsapi", body, &resp); err != nil {
		return paygateway.PayIntent{}, err
	}
	if strings.TrimSpace(resp.PrepayID) == "" {
		return paygateway.PayIntent{}, errors.New("wechat jsapi returned empty prepay_id")
	}
	m, _, err := g.cache.getMerchant(req.Credentials)
	if err != nil {
		return paygateway.PayIntent{}, err
	}
	params, err := SignJSAPIPayload(m.privateKey, appID, resp.PrepayID)
	if err != nil {
		return paygateway.PayIntent{}, err
	}
	return paygateway.PayIntent{
		Channel:     sharedmodel.PayChannelWechat,
		TradeType:   tradeType,
		JSAPIParams: params,
		ExpireAt:    expireAt,
	}, nil
}

// initiateH5 调用微信 /v3/pay/transactions/h5 并在返回的 h5_url 上拼接回跳 redirect_url。
func (g *Gateway) initiateH5(
	ctx context.Context,
	req paygateway.PayRequest,
	expireAt time.Time,
	body map[string]any,
) (paygateway.PayIntent, error) {
	clientIP := strings.TrimSpace(req.ClientIP)
	if clientIP == "" {
		clientIP = "127.0.0.1"
	}
	body["scene_info"] = map[string]any{
		"payer_client_ip": clientIP,
		"h5_info":         map[string]string{"type": "Wap"},
	}
	var resp struct {
		H5URL string `json:"h5_url"`
	}
	if err := g.cache.doJSON(ctx, req.Credentials, http.MethodPost, "/v3/pay/transactions/h5", body, &resp); err != nil {
		return paygateway.PayIntent{}, err
	}
	h5URL := strings.TrimSpace(resp.H5URL)
	if h5URL == "" {
		return paygateway.PayIntent{}, errors.New("wechat h5 returned empty h5_url")
	}
	if ret := strings.TrimSpace(req.ReturnURL); ret != "" {
		sep := "&"
		if !strings.Contains(h5URL, "?") {
			sep = "?"
		}
		h5URL = h5URL + sep + "redirect_url=" + url.QueryEscape(ret)
	}
	return paygateway.PayIntent{
		Channel:   sharedmodel.PayChannelWechat,
		TradeType: sharedmodel.PayTradeTypeH5,
		PayURL:    h5URL,
		ExpireAt:  expireAt,
	}, nil
}

// initiateApp 调用微信 /v3/pay/transactions/app 并生成原生 App SDK 所需的二次签名参数。
func (g *Gateway) initiateApp(
	ctx context.Context,
	req paygateway.PayRequest,
	appID string,
	expireAt time.Time,
	body map[string]any,
) (paygateway.PayIntent, error) {
	var resp struct {
		PrepayID string `json:"prepay_id"`
	}
	if err := g.cache.doJSON(ctx, req.Credentials, http.MethodPost, "/v3/pay/transactions/app", body, &resp); err != nil {
		return paygateway.PayIntent{}, err
	}
	if strings.TrimSpace(resp.PrepayID) == "" {
		return paygateway.PayIntent{}, errors.New("wechat app returned empty prepay_id")
	}
	m, _, err := g.cache.getMerchant(req.Credentials)
	if err != nil {
		return paygateway.PayIntent{}, err
	}
	params, err := SignAppPayload(m.privateKey, appID, req.Credentials.MchID, resp.PrepayID)
	if err != nil {
		return paygateway.PayIntent{}, err
	}
	return paygateway.PayIntent{
		Channel:      sharedmodel.PayChannelWechat,
		TradeType:    sharedmodel.PayTradeTypeApp,
		ClientParams: params,
		ExpireAt:     expireAt,
	}, nil
}

// initiateNative 调用微信 /v3/pay/transactions/native 返回原始二维码链接字符串（由子系统前端自绘）。
func (g *Gateway) initiateNative(
	ctx context.Context,
	req paygateway.PayRequest,
	expireAt time.Time,
	body map[string]any,
) (paygateway.PayIntent, error) {
	var resp struct {
		CodeURL string `json:"code_url"`
	}
	if err := g.cache.doJSON(ctx, req.Credentials, http.MethodPost, "/v3/pay/transactions/native", body, &resp); err != nil {
		return paygateway.PayIntent{}, err
	}
	if strings.TrimSpace(resp.CodeURL) == "" {
		return paygateway.PayIntent{}, errors.New("wechat native returned empty code_url")
	}
	return paygateway.PayIntent{
		Channel:   sharedmodel.PayChannelWechat,
		TradeType: sharedmodel.PayTradeTypeQR,
		QRCode:    strings.TrimSpace(resp.CodeURL),
		ExpireAt:  expireAt,
	}, nil
}

// VerifyPayNotify 校验微信 APIv3 支付回调 RSA-SHA256 签名并解密 AEAD_AES_256_GCM 交易报文。
func (g *Gateway) VerifyPayNotify(ctx context.Context, input paygateway.NotifyInput) (paygateway.VerifiedPayEvent, error) {
	plain, err := g.verifyAndDecryptNotify(ctx, input)
	if err != nil {
		return paygateway.VerifiedPayEvent{}, err
	}
	var tx TransactionPayload
	if err = json.Unmarshal(plain, &tx); err != nil {
		return paygateway.VerifiedPayEvent{}, fmt.Errorf("unmarshal wechat pay notify: %w", err)
	}
	if err = verifyWechatMerchantIdentity(input.Credentials, tx.MchID, tx.AppID); err != nil {
		return paygateway.VerifiedPayEvent{}, err
	}
	if strings.ToUpper(strings.TrimSpace(tx.TradeState)) != "SUCCESS" {
		return paygateway.VerifiedPayEvent{}, paygateway.ErrNotifyIgnored
	}
	paidCents := tx.Amount.PayerTotal
	if paidCents <= 0 {
		paidCents = tx.Amount.Total
	}
	mchID := strings.TrimSpace(tx.MchID)
	if mchID == "" {
		mchID = strings.TrimSpace(input.Credentials.MchID)
	}
	return paygateway.VerifiedPayEvent{
		Channel:        sharedmodel.PayChannelWechat,
		AccountID:      input.Credentials.AccountID,
		OrderNo:        DecodeOrderNo(tx.OutTradeNo),
		OutTradeNo:     strings.TrimSpace(tx.OutTradeNo),
		MchID:          mchID,
		ChannelTradeNo: strings.TrimSpace(tx.TransactionID),
		PaidCents:      paidCents,
		PaidAt:         parseWechatTime(tx.SuccessTime),
		PassbackParams: strings.TrimSpace(tx.Attach),
		RawPayload:     jsonToMap(plain),
	}, nil
}

// QueryPay 主动调用微信 /v3/pay/transactions/out-trade-no/{out_trade_no} 查询单笔订单真实支付状态。
func (g *Gateway) QueryPay(ctx context.Context, req paygateway.QueryPayRequest) (paygateway.VerifiedPayEvent, error) {
	if req.Credentials == nil {
		return paygateway.VerifiedPayEvent{}, errors.New("wechat credentials required")
	}
	path := fmt.Sprintf("/v3/pay/transactions/out-trade-no/%s?mchid=%s",
		url.PathEscape(strings.TrimSpace(req.OrderNo)),
		url.QueryEscape(strings.TrimSpace(req.Credentials.MchID)),
	)
	var tx TransactionPayload
	if err := g.cache.doJSON(ctx, req.Credentials, http.MethodGet, path, nil, &tx); err != nil {
		return paygateway.VerifiedPayEvent{}, err
	}
	if strings.ToUpper(strings.TrimSpace(tx.TradeState)) != "SUCCESS" {
		return paygateway.VerifiedPayEvent{}, paygateway.ErrOrderNotPaid
	}
	paidCents := tx.Amount.PayerTotal
	if paidCents <= 0 {
		paidCents = tx.Amount.Total
	}
	raw, _ := json.Marshal(tx)
	mchID := strings.TrimSpace(tx.MchID)
	if mchID == "" {
		mchID = strings.TrimSpace(req.Credentials.MchID)
	}
	return paygateway.VerifiedPayEvent{
		Channel:        sharedmodel.PayChannelWechat,
		AccountID:      req.Credentials.AccountID,
		OrderNo:        DecodeOrderNo(tx.OutTradeNo),
		OutTradeNo:     strings.TrimSpace(tx.OutTradeNo),
		MchID:          mchID,
		ChannelTradeNo: strings.TrimSpace(tx.TransactionID),
		PaidCents:      paidCents,
		PaidAt:         parseWechatTime(tx.SuccessTime),
		PassbackParams: strings.TrimSpace(tx.Attach),
		RawPayload:     jsonToMap(raw),
	}, nil
}

// ClosePay 主动调用微信关单接口关闭未支付旧交易，避免切渠道或切端重拉导致重复付款。
func (g *Gateway) ClosePay(ctx context.Context, req paygateway.ClosePayRequest) error {
	if req.Credentials == nil || strings.TrimSpace(req.OrderNo) == "" {
		return nil
	}
	path := fmt.Sprintf("/v3/pay/transactions/out-trade-no/%s/close", url.PathEscape(strings.TrimSpace(req.OrderNo)))
	return g.cache.doJSON(ctx, req.Credentials, http.MethodPost, path, map[string]string{
		"mchid": strings.TrimSpace(req.Credentials.MchID),
	}, nil)
}

// InitiateRefund 调用微信 /v3/refund/domestic/refunds 发起原路退款（受理态返回 Succeeded=false 等待异步确认）。
func (g *Gateway) InitiateRefund(ctx context.Context, req paygateway.RefundRequest) (paygateway.RefundResult, error) {
	if req.Credentials == nil {
		return paygateway.RefundResult{}, errors.New("wechat credentials required")
	}
	totalCents := req.TotalCents
	if totalCents <= 0 {
		totalCents = req.RefundCents
	}
	body := map[string]any{
		"out_refund_no": strings.TrimSpace(req.RefundNo),
		"reason":        strings.TrimSpace(req.Reason),
		"amount": map[string]any{
			"refund":   req.RefundCents,
			"total":    totalCents,
			"currency": "CNY",
		},
	}
	if strings.TrimSpace(req.ChannelTradeNo) != "" {
		body["transaction_id"] = strings.TrimSpace(req.ChannelTradeNo)
	} else if strings.TrimSpace(req.OrderNo) != "" {
		body["out_trade_no"] = strings.TrimSpace(req.OrderNo)
	} else {
		return paygateway.RefundResult{}, errors.New("wechat refund requires transaction_id or channel_out_trade_no")
	}
	if strings.TrimSpace(req.NotifyURL) != "" {
		body["notify_url"] = strings.TrimSpace(req.NotifyURL)
	}
	var resp RefundPayload
	if err := g.cache.doJSON(ctx, req.Credentials, http.MethodPost, "/v3/refund/domestic/refunds", body, &resp); err != nil {
		return paygateway.RefundResult{}, err
	}
	status := strings.ToUpper(strings.TrimSpace(resp.Status))
	if status == "CLOSED" || status == "ABNORMAL" {
		return paygateway.RefundResult{}, fmt.Errorf("wechat refund rejected with status %s", status)
	}
	raw, _ := json.Marshal(resp)
	return paygateway.RefundResult{
		Channel:         sharedmodel.PayChannelWechat,
		Succeeded:       status == "SUCCESS",
		ChannelRefundNo: strings.TrimSpace(resp.RefundID),
		RefundedAt:      parseWechatTime(resp.SuccessTime),
		RawPayload:      jsonToMap(raw),
	}, nil
}

// VerifyRefundNotify 校验微信 APIv3 退款回调签名并解密退款结果报文。
func (g *Gateway) VerifyRefundNotify(ctx context.Context, input paygateway.NotifyInput) (paygateway.VerifiedRefundEvent, error) {
	plain, err := g.verifyAndDecryptNotify(ctx, input)
	if err != nil {
		return paygateway.VerifiedRefundEvent{}, err
	}
	var rf RefundPayload
	if err = json.Unmarshal(plain, &rf); err != nil {
		return paygateway.VerifiedRefundEvent{}, fmt.Errorf("unmarshal wechat refund notify: %w", err)
	}
	if err = verifyWechatMerchantIdentity(input.Credentials, rf.MchID, ""); err != nil {
		return paygateway.VerifiedRefundEvent{}, err
	}
	status := strings.ToUpper(strings.TrimSpace(rf.RefundStatus))
	switch status {
	case "SUCCESS":
		return paygateway.VerifiedRefundEvent{
			Channel:         sharedmodel.PayChannelWechat,
			AccountID:       input.Credentials.AccountID,
			RefundNo:        strings.TrimSpace(rf.OutRefundNo),
			OrderNo:         DecodeOrderNo(rf.OutTradeNo),
			ChannelRefundNo: strings.TrimSpace(rf.RefundID),
			RefundCents:     rf.Amount.Refund,
			RefundedAt:      parseWechatTime(rf.SuccessTime),
			RawPayload:      jsonToMap(plain),
		}, nil
	case "CLOSED", "ABNORMAL":
		return paygateway.VerifiedRefundEvent{
			Channel:         sharedmodel.PayChannelWechat,
			AccountID:       input.Credentials.AccountID,
			RefundNo:        strings.TrimSpace(rf.OutRefundNo),
			OrderNo:         DecodeOrderNo(rf.OutTradeNo),
			ChannelRefundNo: strings.TrimSpace(rf.RefundID),
			RefundCents:     rf.Amount.Refund,
			Failed:          true,
			FailReason:      "wechat refund notify status: " + status,
			RawPayload:      jsonToMap(plain),
		}, nil
	default:
		return paygateway.VerifiedRefundEvent{}, paygateway.ErrNotifyIgnored
	}
}

// QueryRefund 主动调用微信 /v3/refund/domestic/refunds/{out_refund_no} 查询异步退款最终状态。
func (g *Gateway) QueryRefund(ctx context.Context, req paygateway.QueryRefundRequest) (paygateway.VerifiedRefundEvent, error) {
	if req.Credentials == nil {
		return paygateway.VerifiedRefundEvent{}, errors.New("wechat credentials required")
	}
	path := fmt.Sprintf("/v3/refund/domestic/refunds/%s", url.PathEscape(strings.TrimSpace(req.RefundNo)))
	var rf RefundPayload
	if err := g.cache.doJSON(ctx, req.Credentials, http.MethodGet, path, nil, &rf); err != nil {
		return paygateway.VerifiedRefundEvent{}, err
	}
	raw, _ := json.Marshal(rf)
	status := strings.ToUpper(strings.TrimSpace(rf.Status))
	switch status {
	case "SUCCESS":
		return paygateway.VerifiedRefundEvent{
			Channel:         sharedmodel.PayChannelWechat,
			AccountID:       req.Credentials.AccountID,
			RefundNo:        strings.TrimSpace(rf.OutRefundNo),
			OrderNo:         DecodeOrderNo(rf.OutTradeNo),
			ChannelRefundNo: strings.TrimSpace(rf.RefundID),
			RefundCents:     rf.Amount.Refund,
			RefundedAt:      parseWechatTime(rf.SuccessTime),
			RawPayload:      jsonToMap(raw),
		}, nil
	case "CLOSED", "ABNORMAL":
		return paygateway.VerifiedRefundEvent{
			Channel:         sharedmodel.PayChannelWechat,
			AccountID:       req.Credentials.AccountID,
			RefundNo:        strings.TrimSpace(rf.OutRefundNo),
			OrderNo:         DecodeOrderNo(rf.OutTradeNo),
			ChannelRefundNo: strings.TrimSpace(rf.RefundID),
			RefundCents:     rf.Amount.Refund,
			Failed:          true,
			FailReason:      "wechat refund query status: " + status,
			RawPayload:      jsonToMap(raw),
		}, paygateway.ErrRefundFailed
	default:
		return paygateway.VerifiedRefundEvent{}, paygateway.ErrRefundNotFinished
	}
}

// verifyAndDecryptNotify 统一执行微信 APIv3 回调时间偏差防重放、请求头验签与 AEAD_AES_256_GCM 资源解密。
func (g *Gateway) verifyAndDecryptNotify(ctx context.Context, input paygateway.NotifyInput) ([]byte, error) {
	if input.Credentials == nil || input.Credentials.Wechat == nil {
		return nil, errors.New("wechat credentials required")
	}
	ts := headerIgnoreCase(input.Headers, "Wechatpay-Timestamp")
	nonce := headerIgnoreCase(input.Headers, "Wechatpay-Nonce")
	sig := headerIgnoreCase(input.Headers, "Wechatpay-Signature")
	serial := headerIgnoreCase(input.Headers, "Wechatpay-Serial")
	if ts == "" || nonce == "" || sig == "" {
		return nil, errors.New("missing wechat signature headers")
	}
	tsUnix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return nil, errors.New("invalid wechat timestamp header")
	}
	skew := time.Since(time.Unix(tsUnix, 0))
	if skew < -wechatNotifyMaxSkew || skew > wechatNotifyMaxSkew {
		return nil, errors.New("wechat notify timestamp out of allowed skew window")
	}
	pub, err := g.cache.resolveVerifyKey(ctx, input.Credentials, serial)
	if err != nil {
		return nil, err
	}
	message := fmt.Sprintf("%s\n%s\n%s\n", ts, nonce, string(input.Body))
	if err = verifySHA256WithRSA(pub, message, sig); err != nil {
		return nil, err
	}
	var env NotifyEnvelope
	if err = json.Unmarshal(input.Body, &env); err != nil {
		return nil, fmt.Errorf("unmarshal wechat notify envelope: %w", err)
	}
	return DecryptAEAD(
		input.Credentials.Wechat.APIV3Key,
		env.Resource.AssociatedData,
		env.Resource.Nonce,
		env.Resource.Ciphertext,
	)
}

// verifyWechatMerchantIdentity 校验解密后的 mchid 与 appid 是否归属当前回调收单账号，防止跨账号串改通知。
func verifyWechatMerchantIdentity(creds *paygateway.AccountCredentials, mchID, appID string) error {
	if got := strings.TrimSpace(mchID); got != "" && got != strings.TrimSpace(creds.MchID) {
		return fmt.Errorf("wechat mchid mismatch: got=%s want=%s", got, creds.MchID)
	}
	gotApp := strings.TrimSpace(appID)
	if gotApp == "" || creds.Wechat == nil {
		return nil
	}
	allowed := []string{
		strings.TrimSpace(creds.AppID),
		strings.TrimSpace(creds.Wechat.AppIDs.MP),
		strings.TrimSpace(creds.Wechat.AppIDs.MiniApp),
		strings.TrimSpace(creds.Wechat.AppIDs.App),
		strings.TrimSpace(creds.Wechat.AppIDs.Web),
	}
	for _, a := range allowed {
		if a != "" && a == gotApp {
			return nil
		}
	}
	return fmt.Errorf("wechat appid mismatch: got=%s", gotApp)
}
