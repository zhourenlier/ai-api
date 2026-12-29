package commerce

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/paygateway"
	"project.com/pkg/paygateway/wechat"
	"project.com/services/api/model"
)

// buildWechatCheckoutOAuth 为公共收银台构造微信内置浏览器无感静默授权（snsapi_base）跳转地址与公开服务号 AppID。
func (u *OrderUsecase) buildWechatCheckoutOAuth(
	ctx context.Context,
	target model.ProductTarget,
	payCtx model.OrderPayContext,
	payToken string,
	channels []string,
) (string, string) {
	if !payCtx.View.IsTemp || !slices.Contains(channels, "wechat") {
		return "", ""
	}
	setting, err := u.orders.GetPaymentChannels(ctx, target.ID)
	if err != nil || !setting.Wechat.Enabled {
		return "", ""
	}
	code := strings.TrimSpace(payCtx.WechatMchCode)
	if code == "" {
		code = strings.TrimSpace(setting.Wechat.DefaultAccountCode)
	}
	if code == "" {
		return "", ""
	}
	acc, err := u.orders.GetPaymentAccountByCode(ctx, code)
	if err != nil || acc.Status != sharedmodel.PaymentAccountStatusEnabled {
		return "", ""
	}
	mpAppID := sharedmodel.ResolveWechatAppID(acc.AppID, acc.Config.WechatAppIDs, sharedmodel.PayTradeTypeJSAPI)
	if mpAppID == "" || u.tokens == nil {
		return mpAppID, ""
	}
	token := strings.TrimSpace(payToken)
	if token == "" {
		exp := time.Now().UTC().Add(sharedmodel.TempOrderDefaultTTL)
		if payCtx.View.ExpireAt != nil && !payCtx.View.ExpireAt.IsZero() {
			exp = *payCtx.View.ExpireAt
		}
		token = u.tokens.Sign(target.ID, payCtx.View.OrderNo, exp)
	}
	state := u.tokens.SignCheckoutOAuthState(target.Key, payCtx.View.OrderNo, token, time.Now().UTC())
	redirectURI := u.renderURL("{common_url}/oauth/wechat/callback", nil)
	oauthURL := fmt.Sprintf(
		"https://open.weixin.qq.com/connect/oauth2/authorize?appid=%s&redirect_uri=%s&response_type=code&scope=snsapi_base&state=%s#wechat_redirect",
		url.QueryEscape(mpAppID),
		url.QueryEscape(redirectURI),
		url.QueryEscape(state),
	)
	return mpAppID, oauthURL
}

// resolveWechatPayerOpenID 为 jsapi/miniapp 解析付款人 OpenID（支持 oauthCode 现场换取及已绑定记录复用，Secret 留空回退 oauth_apps）。
func (u *OrderUsecase) resolveWechatPayerOpenID(
	ctx context.Context,
	productID, userID int,
	creds *paygateway.AccountCredentials,
	tradeType, oauthCode string,
) (string, error) {
	if tradeType != sharedmodel.PayTradeTypeJSAPI && tradeType != sharedmodel.PayTradeTypeMiniApp {
		return "", nil
	}
	if creds == nil || creds.Wechat == nil {
		return "", model.NewError(model.ErrorInvalid, "PAYMENT_CHANNEL_NOT_CONFIGURED", "微信账号凭证未完整配置")
	}
	appID := sharedmodel.ResolveWechatAppID(creds.AppID, creds.Wechat.AppIDs, tradeType)
	if appID == "" {
		return "", model.NewError(model.ErrorInvalid, "PAYMENT_CHANNEL_NOT_CONFIGURED", "当前微信账号未配置对应端的 AppID")
	}
	code := strings.TrimSpace(oauthCode)
	if code != "" {
		appSecret := u.resolveWechatAppSecret(ctx, creds, tradeType, appID)
		if appSecret == "" {
			return "", model.NewError(model.ErrorInvalid, "WECHAT_APP_SECRET_MISSING", "未配置对应公众号/小程序 AppSecret，请在支付账号或第三方登录应用池中补充")
		}
		var (
			openID string
			err    error
		)
		if tradeType == sharedmodel.PayTradeTypeMiniApp {
			openID, err = wechat.ExchangeMiniAppOpenID(ctx, appID, appSecret, code)
		} else {
			openID, err = wechat.ExchangeMPOpenID(ctx, appID, appSecret, code)
		}
		if err != nil {
			return "", model.NewError(model.ErrorInvalid, "WECHAT_OAUTH_CODE_INVALID", "微信授权码无效或已过期，请重新发起支付")
		}
		return openID, nil
	}
	if bound, err := u.orders.FindUserWechatOpenID(ctx, productID, userID, appID); err == nil && bound != "" {
		return bound, nil
	}
	return "", model.NewError(model.ErrorInvalid, "WECHAT_OPENID_REQUIRED", "当前支付形态需要先完成微信静默授权以获取 OpenID")
}

// resolveWechatAppSecret 优先读取支付账号内独立配置的 Secret，留空时自动按 AppID 回退主库 oauth_apps 密钥（带 Redis 缓存）。
func (u *OrderUsecase) resolveWechatAppSecret(ctx context.Context, creds *paygateway.AccountCredentials, tradeType, appID string) string {
	if creds.Wechat != nil {
		if tradeType == sharedmodel.PayTradeTypeMiniApp && strings.TrimSpace(creds.Wechat.MiniAppSecret) != "" {
			return strings.TrimSpace(creds.Wechat.MiniAppSecret)
		}
		if tradeType == sharedmodel.PayTradeTypeJSAPI && strings.TrimSpace(creds.Wechat.MPSecret) != "" {
			return strings.TrimSpace(creds.Wechat.MPSecret)
		}
	}
	cipherText, err := u.orders.GetWechatOAuthSecretCipherByAppID(ctx, appID)
	if err != nil || cipherText == "" || u.oauthCipher == nil {
		return ""
	}
	plain, err := u.oauthCipher.Decrypt(cipherText)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(plain)
}
