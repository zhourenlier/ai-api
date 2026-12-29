package biz

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	sharedmodel "project.com/model"
	"project.com/pkg/paygateway"
	commonmodel "project.com/services/common/model"
)

const (
	wechatNotifyOKBody   = `{"code":"SUCCESS","message":"成功"}`
	wechatNotifyFailBody = `{"code":"FAIL","message":"处理失败"}`
)

// handleWechatNotify 定位微信收单账号、解密运行时凭证并按通知事件类型分发至支付或退款回调处理。
func (u *WebhookUsecase) handleWechatNotify(ctx context.Context, req commonmodel.WebhookNotifyRequest) (commonmodel.WebhookNotifyResult, error) {
	code := strings.TrimSpace(req.AccountCode)
	if code == "" {
		u.logWarn("wechat webhook missing account_code in path")
		return jsonResp(400, wechatNotifyFailBody), commonmodel.ErrPaymentAccountNotFound
	}
	acc, err := u.repo.GetAccountByCode(ctx, code)
	if err != nil || acc.Provider != sharedmodel.PayChannelWechat {
		u.logWarn("wechat webhook account not found", "account_code", code, "error", err)
		return jsonResp(400, wechatNotifyFailBody), commonmodel.ErrPaymentAccountNotFound
	}
	creds, err := u.cipher.DecryptAccountCredentials(paygateway.DecryptAccountInput{
		AccountID: acc.ID,
		Code:      acc.Code,
		Provider:  acc.Provider,
		MchID:     acc.MchID,
		AppID:     acc.AppID,
		SignMode:  acc.SignMode,
		IsSandbox: acc.IsSandbox,
		Config:    acc.Config,
		UpdatedAt: acc.UpdatedAt,
	})
	if err != nil {
		return jsonResp(500, wechatNotifyFailBody), err
	}
	gw, err := u.gateways.Get(sharedmodel.PayChannelWechat)
	if err != nil {
		return jsonResp(500, wechatNotifyFailBody), err
	}

	if req.IsRefund || isWechatRefundEnvelope(req.Body) {
		return u.handleWechatRefundNotify(ctx, gw, creds, req)
	}
	return u.handleWechatPayNotify(ctx, gw, creds, req)
}

// handleWechatPayNotify 验签解密微信支付异步通知并交由统一入账编排执行转正或重复付款建单。
func (u *WebhookUsecase) handleWechatPayNotify(
	ctx context.Context,
	gw paygateway.Gateway,
	creds *paygateway.AccountCredentials,
	req commonmodel.WebhookNotifyRequest,
) (commonmodel.WebhookNotifyResult, error) {
	ev, err := gw.VerifyPayNotify(ctx, paygateway.NotifyInput{Headers: req.Headers, Body: req.Body, Credentials: creds})
	if err != nil {
		if errors.Is(err, paygateway.ErrNotifyIgnored) {
			return jsonResp(200, wechatNotifyOKBody), nil
		}
		u.logWarn("wechat pay notify verify failed", "account_code", creds.Code, "error", err)
		return jsonResp(400, wechatNotifyFailBody), commonmodel.ErrInvalidWebhookSignature
	}
	return u.settleVerifiedPay(ctx, settleVerifiedPayInput{
		Gateway:   gw,
		Creds:     creds,
		Event:     ev,
		ProductID: req.ProductID,
		OKResp:    jsonResp(200, wechatNotifyOKBody),
		FailResp:  jsonResp(500, wechatNotifyFailBody),
	})
}

// handleWechatRefundNotify 验签解密微信退款异步通知并交由统一退款编排推进成功终态或回滚失败终态。
func (u *WebhookUsecase) handleWechatRefundNotify(
	ctx context.Context,
	gw paygateway.Gateway,
	creds *paygateway.AccountCredentials,
	req commonmodel.WebhookNotifyRequest,
) (commonmodel.WebhookNotifyResult, error) {
	ev, err := gw.VerifyRefundNotify(ctx, paygateway.NotifyInput{Headers: req.Headers, Body: req.Body, Credentials: creds})
	if err != nil {
		if errors.Is(err, paygateway.ErrNotifyIgnored) {
			return jsonResp(200, wechatNotifyOKBody), nil
		}
		u.logWarn("wechat refund notify verify failed", "account_code", creds.Code, "error", err)
		return jsonResp(400, wechatNotifyFailBody), commonmodel.ErrInvalidWebhookSignature
	}
	return u.settleVerifiedRefund(ctx, settleVerifiedRefundInput{
		Gateway:   gw,
		Event:     ev,
		ProductID: req.ProductID,
		OKResp:    jsonResp(200, wechatNotifyOKBody),
		FailResp:  jsonResp(500, wechatNotifyFailBody),
	})
}

// isWechatRefundEnvelope 根据微信通知外层 event_type 前缀判断是否为退款类回调。
func isWechatRefundEnvelope(body []byte) bool {
	var env struct {
		EventType string `json:"event_type"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return false
	}
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(env.EventType)), "REFUND.")
}
