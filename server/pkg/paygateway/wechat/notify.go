package wechat

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// AttachPayload 描述微信下单 attach 字段中透传并在支付回调中原样回传的跨库定位上下文（<= 128 字节）。
type AttachPayload struct {
	ProductID int
	AccountID int
}

// NotifyEnvelope 描述微信 APIv3 支付与退款异步通知的外层加密信封结构。
type NotifyEnvelope struct {
	ID           string `json:"id"`
	CreateTime   string `json:"create_time"`
	EventType    string `json:"event_type"`
	ResourceType string `json:"resource_type"`
	Summary      string `json:"summary"`
	Resource     struct {
		Algorithm      string `json:"algorithm"`
		Ciphertext     string `json:"ciphertext"`
		AssociatedData string `json:"associated_data"`
		OriginalType   string `json:"original_type"`
		Nonce          string `json:"nonce"`
	} `json:"resource"`
}

// TransactionPayload 描述微信 APIv3 支付查询或回调解密后的标准交易结构。
type TransactionPayload struct {
	AppID          string `json:"appid"`
	MchID          string `json:"mchid"`
	OutTradeNo     string `json:"out_trade_no"`
	TransactionID  string `json:"transaction_id"`
	TradeType      string `json:"trade_type"`
	TradeState     string `json:"trade_state"`
	TradeStateDesc string `json:"trade_state_desc"`
	SuccessTime    string `json:"success_time"`
	Attach         string `json:"attach"`
	Amount         struct {
		Total      int64  `json:"total"`
		PayerTotal int64  `json:"payer_total"`
		Currency   string `json:"currency"`
	} `json:"amount"`
}

// RefundPayload 描述微信 APIv3 退款查询或退款回调解密后的标准结构。
type RefundPayload struct {
	MchID         string `json:"mchid"`
	OutTradeNo    string `json:"out_trade_no"`
	TransactionID string `json:"transaction_id"`
	OutRefundNo   string `json:"out_refund_no"`
	RefundID      string `json:"refund_id"`
	RefundStatus  string `json:"refund_status"`
	Status        string `json:"status"`
	SuccessTime   string `json:"success_time"`
	Amount        struct {
		Total       int64 `json:"total"`
		Refund      int64 `json:"refund"`
		PayerTotal  int64 `json:"payer_total"`
		PayerRefund int64 `json:"payer_refund"`
	} `json:"amount"`
}

// EncodeAttach 将产品 ID 与收单账号 ID 编码为紧凑的微信 attach 字符串（如 p=1&a=2）。
func EncodeAttach(productID, accountID int) string {
	return fmt.Sprintf("p=%d&a=%d", productID, accountID)
}

// DecodeAttach 解析微信支付回调 attach 字段中的产品 ID 与收单账号 ID。
func DecodeAttach(raw string) AttachPayload {
	var out AttachPayload
	vals, err := url.ParseQuery(strings.TrimSpace(raw))
	if err != nil {
		return out
	}
	if pid, err := strconv.Atoi(strings.TrimSpace(vals.Get("p"))); err == nil && pid > 0 {
		out.ProductID = pid
	}
	if aid, err := strconv.Atoi(strings.TrimSpace(vals.Get("a"))); err == nil && aid > 0 {
		out.AccountID = aid
	}
	return out
}

// EncodeOutTradeNo 为微信支付生成防 OUT_TRADE_NO_USED 冲突的商户订单号（seq<=0 用原单号，否则追加 W{seq}，严守 <= 32 字符）。
func EncodeOutTradeNo(orderNo string, seq int) string {
	base := strings.TrimSpace(orderNo)
	if seq <= 0 {
		return base
	}
	suffix := fmt.Sprintf("W%d", seq)
	if len(base)+len(suffix) <= 32 {
		return base + suffix
	}
	return base[:32-len(suffix)] + suffix
}

// DecodeOrderNo 从微信返回的 out_trade_no 还原主业务订单号（自动剥离末尾 W{数字} 切端重拉后缀）。
func DecodeOrderNo(outTradeNo string) string {
	s := strings.TrimSpace(outTradeNo)
	idx := strings.LastIndex(s, "W")
	if idx <= 0 || idx >= len(s)-1 {
		return s
	}
	tail := s[idx+1:]
	for _, ch := range tail {
		if ch < '0' || ch > '9' {
			return s
		}
	}
	return s[:idx]
}

// DecryptAEAD 使用商户 32 字节 APIv3 密钥解密微信回调或平台证书中的 AEAD_AES_256_GCM 密文。
func DecryptAEAD(apiV3Key, associatedData, nonce, ciphertextB64 string) ([]byte, error) {
	key := []byte(strings.TrimSpace(apiV3Key))
	if len(key) != 32 {
		return nil, errors.New("wechat api v3 key must be 32 bytes")
	}
	ciphertext, err := base64.StdEncoding.DecodeString(strings.TrimSpace(ciphertextB64))
	if err != nil {
		return nil, fmt.Errorf("decode aead ciphertext: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonceBytes := []byte(nonce)
	if len(nonceBytes) != gcm.NonceSize() {
		return nil, errors.New("invalid aead nonce length")
	}
	plain, err := gcm.Open(nil, nonceBytes, ciphertext, []byte(associatedData))
	if err != nil {
		return nil, fmt.Errorf("aead decrypt failed: %w", err)
	}
	return plain, nil
}

// headerIgnoreCase 不区分大小写地读取微信异步通知 HTTP 请求头值。
func headerIgnoreCase(headers map[string]string, target string) string {
	for k, v := range headers {
		if strings.EqualFold(strings.TrimSpace(k), target) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// parseWechatTime 解析微信 APIv3 返回的 RFC3339 时间字符串，解析失败回退当前 UTC 时间。
func parseWechatTime(raw string) time.Time {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Now().UTC()
	}
	if parsed, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return parsed.UTC()
	}
	return time.Now().UTC()
}

// jsonToMap 将原始 JSON 字节解码为便于落库 JSONB 的键值映射。
func jsonToMap(raw []byte) map[string]any {
	out := make(map[string]any)
	_ = json.Unmarshal(raw, &out)
	return out
}
