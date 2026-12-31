package model

import (
	"strings"
	"time"
)

const (
	// SMSSendStatusSent 表示短信已由目标通道受理发送成功。
	SMSSendStatusSent = 1
	// SMSSendStatusRetrying 表示本次投递遇到瞬时错误，已进入阶梯重试队列等待下次投递。
	SMSSendStatusRetrying = 2
	// SMSSendStatusFailed 表示本次投递遇到永久错误或已耗尽重试上限，转入死信队列。
	SMSSendStatusFailed = 3

	// SMSProviderLog 标识本地结构化日志桩短信通道。
	SMSProviderLog = "log"
	// SMSProviderAliyun 标识阿里云短信网关通道。
	SMSProviderAliyun = "aliyun"
	// SMSProviderTencent 标识腾讯云短信网关通道。
	SMSProviderTencent = "tencent"
)

var smsSendStatusNames = map[int]string{
	SMSSendStatusSent:     "sent",
	SMSSendStatusRetrying: "retrying",
	SMSSendStatusFailed:   "failed",
}

var smsSendStatusLabels = map[int]string{
	SMSSendStatusSent:     "发送成功",
	SMSSendStatusRetrying: "重试中",
	SMSSendStatusFailed:   "发送失败",
}

var validSMSProviders = map[string]struct{}{
	SMSProviderLog:     {},
	SMSProviderAliyun:  {},
	SMSProviderTencent: {},
}

// SMSSendLogRecord 描述产品子库 sms_send_logs 分区表中的单条脱敏短信投递流水值对象（严禁包含明文验证码）。
type SMSSendLogRecord struct {
	ID                int
	MessageID         string
	CorrelationID     string
	Phone             string
	Scene             string
	Provider          string
	SignName          string
	TemplateID        string
	Status            int
	RetryCount        int
	DurationMS        int64
	ProviderRequestID string
	ProviderSerialNo  string
	ErrorCode         string
	ErrorMessage      string
	CreatedAt         time.Time
}

// IsValidSMSSendStatus 校验短信发送日志状态枚举值是否合法（1=成功、2=重试中、3=失败）。
func IsValidSMSSendStatus(status int) bool {
	_, ok := smsSendStatusNames[status]
	return ok
}

// SMSSendStatusName 返回短信发送状态对应的英文语义名，未知值返回 unknown。
func SMSSendStatusName(status int) string {
	if name, ok := smsSendStatusNames[status]; ok {
		return name
	}
	return "unknown"
}

// SMSSendStatusLabel 返回短信发送状态对应的中文标签，未知值返回未知状态。
func SMSSendStatusLabel(status int) string {
	if label, ok := smsSendStatusLabels[status]; ok {
		return label
	}
	return "未知状态"
}

// IsValidSMSProvider 校验短信通道标识是否属于受支持的白名单枚举（log / aliyun / tencent）。
func IsValidSMSProvider(provider string) bool {
	_, ok := validSMSProviders[strings.ToLower(strings.TrimSpace(provider))]
	return ok
}
