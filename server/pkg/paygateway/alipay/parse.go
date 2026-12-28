package alipay

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var shanghaiLoc = time.FixedZone("Asia/Shanghai", 8*3600)

// NotifyMeta 描述在验签前从支付宝明文表单中提取的路由定位元信息（供无 account_code 兜底回调使用）。
type NotifyMeta struct {
	AppID          string
	OutTradeNo     string
	TradeNo        string
	TradeStatus    string
	PassbackParams string
	OutBizNo       string
	RefundFee      string
	ProductID      int
	AccountID      int
}

// PassbackPayload 描述下单时透传给支付宝并在异步通知中原样回传的跨库定位上下文。
type PassbackPayload struct {
	ProductID int `json:"pid"`
	AccountID int `json:"aid"`
}

// EncodePassback 将产品 ID 与收单账号 ID 序列化为支付宝 passback_params 字符串。
func EncodePassback(productID, accountID int) string {
	raw, _ := json.Marshal(PassbackPayload{ProductID: productID, AccountID: accountID})
	return url.QueryEscape(string(raw))
}

// DecodePassback 解析支付宝异步通知中的 passback_params 字段，提取产品 ID 与账号 ID。
func DecodePassback(raw string) PassbackPayload {
	var payload PassbackPayload
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return payload
	}
	if unescaped, err := url.QueryUnescape(trimmed); err == nil {
		trimmed = unescaped
	}
	_ = json.Unmarshal([]byte(trimmed), &payload)
	return payload
}

// ParseNotifyMeta 从支付宝 application/x-www-form-urlencoded 通知体提取定位元数据。
func ParseNotifyMeta(body []byte) (NotifyMeta, url.Values, error) {
	values, err := url.ParseQuery(string(body))
	if err != nil {
		return NotifyMeta{}, nil, fmt.Errorf("parse alipay notify form: %w", err)
	}
	pb := DecodePassback(values.Get("passback_params"))
	return NotifyMeta{
		AppID:          strings.TrimSpace(values.Get("app_id")),
		OutTradeNo:     strings.TrimSpace(values.Get("out_trade_no")),
		TradeNo:        strings.TrimSpace(values.Get("trade_no")),
		TradeStatus:    strings.TrimSpace(values.Get("trade_status")),
		PassbackParams: strings.TrimSpace(values.Get("passback_params")),
		OutBizNo:       strings.TrimSpace(values.Get("out_biz_no")),
		RefundFee:      strings.TrimSpace(values.Get("refund_fee")),
		ProductID:      pb.ProductID,
		AccountID:      pb.AccountID,
	}, values, nil
}

// CentsToYuan 将整数分精确格式化为支付宝要求的两位小数元字符串（避免浮点精度误差）。
func CentsToYuan(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	yuan := cents / 100
	rem := cents % 100
	if neg {
		return fmt.Sprintf("-%d.%02d", yuan, rem)
	}
	return fmt.Sprintf("%d.%02d", yuan, rem)
}

// YuanToCents 将支付宝返回的元金额字符串精确转换为整数分（禁止使用浮点运算）。
func YuanToCents(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, errors.New("empty amount string")
	}
	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("invalid amount format: %s", s)
	}
	yuan, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || yuan < 0 {
		return 0, fmt.Errorf("invalid yuan part: %s", s)
	}
	var frac int64
	if len(parts) == 2 {
		f := parts[1]
		switch len(f) {
		case 0:
			frac = 0
		case 1:
			v, parseErr := strconv.ParseInt(f, 10, 64)
			if parseErr != nil || v < 0 {
				return 0, fmt.Errorf("invalid fraction part: %s", s)
			}
			frac = v * 10
		case 2:
			v, parseErr := strconv.ParseInt(f, 10, 64)
			if parseErr != nil || v < 0 {
				return 0, fmt.Errorf("invalid fraction part: %s", s)
			}
			frac = v
		default:
			return 0, fmt.Errorf("amount precision exceeds 2 decimals: %s", s)
		}
	}
	return yuan*100 + frac, nil
}

// FormatTimeExpire 将订单截止时间转为支付宝标准东八区时间字符串（YYYY-MM-DD HH:MM:SS）。
func FormatTimeExpire(t time.Time) string {
	return t.In(shanghaiLoc).Format("2006-01-02 15:04:05")
}

// ParseAlipayTime 解析支付宝通知中的东八区时间字符串，解析失败时回退当前 UTC 时间。
func ParseAlipayTime(raw string) time.Time {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Now().UTC()
	}
	if parsed, err := time.ParseInLocation("2006-01-02 15:04:05", trimmed, shanghaiLoc); err == nil {
		return parsed.UTC()
	}
	return time.Now().UTC()
}

// valuesToMap 将支付宝表单 url.Values 展平为便于持久化至 jsonb 的键值对象。
func valuesToMap(values url.Values) map[string]any {
	out := make(map[string]any, len(values))
	for k, v := range values {
		if len(v) == 1 {
			out[k] = v[0]
		} else if len(v) > 1 {
			out[k] = v
		}
	}
	return out
}
