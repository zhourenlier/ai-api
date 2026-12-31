package sms

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"project.com/conf"
	sharedmodel "project.com/model"
)

const (
	aliyunSMSAction      = "SendSms"
	aliyunSMSVersion     = "2017-05-25"
	aliyunSMSContentType = "application/x-www-form-urlencoded"
)

// AliyunSender 基于 Go 标准库原生实现阿里云短信 V3（ACS3-HMAC-SHA256）驱动。
type AliyunSender struct {
	accessKeyID      string
	accessKeySecret  string
	endpoint         string
	codeParamKey     string
	expireMinutesKey string
	timeout          time.Duration
	client           *http.Client
	nowFunc          func() time.Time
}

type aliyunSendSMSResponse struct {
	Code      string `json:"Code"`
	Message   string `json:"Message"`
	RequestID string `json:"RequestId"`
	BizID     string `json:"BizId"`
}

// NewAliyunSender 按全局短信配置、阿里云顶层凭证与运行环境构建阿里云短信驱动实例。
func NewAliyunSender(cfg conf.SMS, topAliyun conf.Aliyun, env string) *AliyunSender {
	ak, sk := cfg.EffectiveAliyunCredentials(topAliyun)
	codeKey := strings.TrimSpace(cfg.Aliyun.CodeParamKey)
	if codeKey == "" {
		codeKey = "code"
	}
	timeout := cfg.HTTPTimeout
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}
	return &AliyunSender{
		accessKeyID:      ak,
		accessKeySecret:  sk,
		endpoint:         cfg.EffectiveAliyunEndpoint(env),
		codeParamKey:     codeKey,
		expireMinutesKey: strings.TrimSpace(cfg.Aliyun.ExpireMinutesKey),
		timeout:          timeout,
		client:           newNoRedirectHTTPClient(timeout),
		nowFunc:          func() time.Time { return time.Now().UTC() },
	}
}

// Provider 返回阿里云短信通道标识。
func (s *AliyunSender) Provider() string {
	return conf.SMSProviderAliyun
}

// Send 按阿里云 ACS3-HMAC-SHA256 协议签名并调用 SendSms 接口，精确分类瞬时与永久错误。
func (s *AliyunSender) Send(ctx context.Context, msg Message) (SendResult, error) {
	if err := s.validateSendInput(msg); err != nil {
		return SendResult{}, err
	}
	bodyBytes, err := s.encodeFormBody(msg)
	if err != nil {
		return SendResult{}, fmt.Errorf("%w: encode aliyun template param: %v", ErrInvalidMessage, err)
	}
	reqCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	req, err := s.buildSignedRequest(reqCtx, bodyBytes)
	if err != nil {
		return SendResult{}, &GatewayError{
			Provider:  conf.SMSProviderAliyun,
			Code:      "SMS_REQUEST_BUILD_FAILED",
			Message:   err.Error(),
			Permanent: true,
			Cause:     err,
		}
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return SendResult{}, &GatewayError{
			Provider:  conf.SMSProviderAliyun,
			Code:      "SMS_HTTP_ERROR",
			Message:   err.Error(),
			Permanent: false,
			Cause:     err,
		}
	}
	defer func() { _ = resp.Body.Close() }()

	rawBody, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes))
	if readErr != nil {
		return SendResult{}, &GatewayError{
			Provider:   conf.SMSProviderAliyun,
			Code:       "SMS_HTTP_READ_ERROR",
			Message:    readErr.Error(),
			HTTPStatus: resp.StatusCode,
			Permanent:  false,
			Cause:      readErr,
		}
	}
	return parseAliyunResponse(resp.StatusCode, rawBody)
}

// validateSendInput 校验阿里云短信发送所需的业务字段、签名模板与 AK/SK 凭证完整性。
func (s *AliyunSender) validateSendInput(msg Message) error {
	phone := strings.TrimSpace(msg.Phone)
	scene := strings.ToLower(strings.TrimSpace(msg.Scene))
	code := strings.TrimSpace(msg.Code)
	if phone == "" || !sharedmodel.IsValidSmsScene(scene) || code == "" {
		return fmt.Errorf("%w: phone, valid scene, and code are required", ErrInvalidMessage)
	}
	if strings.TrimSpace(msg.SignName) == "" || strings.TrimSpace(msg.TemplateID) == "" {
		return &GatewayError{
			Provider:  conf.SMSProviderAliyun,
			Code:      "SMS_TEMPLATE_NOT_CONFIGURED",
			Message:   "signName and templateId are required for aliyun sms",
			Permanent: true,
			Cause:     ErrTemplateNotConfigured,
		}
	}
	if s.accessKeyID == "" || s.accessKeySecret == "" {
		return &GatewayError{
			Provider:  conf.SMSProviderAliyun,
			Code:      "SMS_CREDENTIALS_NOT_CONFIGURED",
			Message:   "aliyun access_key_id and access_key_secret are required",
			Permanent: true,
		}
	}
	return nil
}

// encodeFormBody 编码阿里云 SendSms 所需的 application/x-www-form-urlencoded 请求体并清洗国内 +86 前缀。
func (s *AliyunSender) encodeFormBody(msg Message) ([]byte, error) {
	params := map[string]string{
		s.codeParamKey: strings.TrimSpace(msg.Code),
	}
	if s.expireMinutesKey != "" {
		params[s.expireMinutesKey] = strconv.Itoa(expireMinutesFromSeconds(msg.ExpireSeconds))
	}
	templateParam, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	form := url.Values{}
	form.Set("PhoneNumbers", normalizeAliyunPhone(msg.Phone))
	form.Set("SignName", strings.TrimSpace(msg.SignName))
	form.Set("TemplateCode", strings.TrimSpace(msg.TemplateID))
	form.Set("TemplateParam", string(templateParam))
	return []byte(form.Encode()), nil
}

// buildSignedRequest 构造并计算符合阿里云官方 ACS3-HMAC-SHA256 规范的 HTTP POST 请求。
func (s *AliyunSender) buildSignedRequest(ctx context.Context, body []byte) (*http.Request, error) {
	targetURL := strings.TrimRight(s.endpoint, "/") + "/"
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	dateStr := s.nowFunc().UTC().Format("2006-01-02T15:04:05Z")
	nonce := randomHexNonce(16)
	payloadHash := sha256Hex(body)
	host := parsed.Host

	canonicalHeaders := fmt.Sprintf(
		"content-type:%s\nhost:%s\nx-acs-action:%s\nx-acs-content-sha256:%s\nx-acs-date:%s\nx-acs-signature-nonce:%s\nx-acs-version:%s\n",
		aliyunSMSContentType, host, aliyunSMSAction, payloadHash, dateStr, nonce, aliyunSMSVersion,
	)
	signedHeaders := "content-type;host;x-acs-action;x-acs-content-sha256;x-acs-date;x-acs-signature-nonce;x-acs-version"
	canonicalRequest := fmt.Sprintf("POST\n/\n\n%s\n%s\n%s", canonicalHeaders, signedHeaders, payloadHash)
	stringToSign := "ACS3-HMAC-SHA256\n" + sha256Hex([]byte(canonicalRequest))
	signature := hex.EncodeToString(hmacSHA256([]byte(s.accessKeySecret), stringToSign))
	authHeader := fmt.Sprintf("ACS3-HMAC-SHA256 Credential=%s,SignedHeaders=%s,Signature=%s", s.accessKeyID, signedHeaders, signature)

	req.Host = host
	req.Header.Set("Content-Type", aliyunSMSContentType)
	req.Header.Set("x-acs-action", aliyunSMSAction)
	req.Header.Set("x-acs-version", aliyunSMSVersion)
	req.Header.Set("x-acs-date", dateStr)
	req.Header.Set("x-acs-signature-nonce", nonce)
	req.Header.Set("x-acs-content-sha256", payloadHash)
	req.Header.Set("Authorization", authHeader)
	return req, nil
}

// parseAliyunResponse 解析阿里云 SendSms 响应 JSON 并按 HTTP 状态码与业务码执行瞬时/永久错误分级。
func parseAliyunResponse(statusCode int, rawBody []byte) (SendResult, error) {
	var parsed aliyunSendSMSResponse
	_ = json.Unmarshal(rawBody, &parsed)
	if statusCode >= 200 && statusCode < 300 && strings.EqualFold(strings.TrimSpace(parsed.Code), "OK") {
		return SendResult{
			Provider:          conf.SMSProviderAliyun,
			ProviderRequestID: strings.TrimSpace(parsed.RequestID),
			ProviderSerialNo:  strings.TrimSpace(parsed.BizID),
		}, nil
	}
	code := strings.TrimSpace(parsed.Code)
	if code == "" {
		code = fmt.Sprintf("HTTP_%d", statusCode)
	}
	message := strings.TrimSpace(parsed.Message)
	if message == "" {
		message = strings.TrimSpace(string(rawBody))
	}
	return SendResult{}, &GatewayError{
		Provider:          conf.SMSProviderAliyun,
		Code:              code,
		Message:           message,
		HTTPStatus:        statusCode,
		ProviderRequestID: strings.TrimSpace(parsed.RequestID),
		ProviderSerialNo:  strings.TrimSpace(parsed.BizID),
		Permanent:         classifyAliyunPermanentError(statusCode, code),
	}
}

// classifyAliyunPermanentError 依据阿里云错误码与 HTTP 状态判定是否为不可重试的永久错误。
func classifyAliyunPermanentError(httpStatus int, code string) bool {
	if httpStatus == http.StatusRequestTimeout || httpStatus == http.StatusTooManyRequests || httpStatus >= http.StatusInternalServerError {
		return false
	}
	upper := strings.ToUpper(strings.TrimSpace(code))
	switch {
	case strings.HasPrefix(upper, "ISP.SYSTEM_ERROR"),
		strings.HasPrefix(upper, "THROTTLING"),
		strings.HasPrefix(upper, "SERVICEUNAVAILABLE"),
		strings.HasPrefix(upper, "INTERNALERROR"),
		strings.Contains(upper, "TIMEOUT"):
		return false
	case strings.HasPrefix(upper, "ISV."),
		strings.HasPrefix(upper, "INVALIDACCESSKEYID"),
		strings.HasPrefix(upper, "SIGNATUREDOESNOTMATCH"),
		strings.HasPrefix(upper, "FORBIDDEN"),
		strings.HasPrefix(upper, "MISSING"),
		strings.HasPrefix(upper, "INVALID"),
		upper == "ISP.RAM_PERMISSION_DENY":
		return true
	case httpStatus >= 400 && httpStatus < 500:
		return true
	default:
		return false
	}
}

// normalizeAliyunPhone 清洗中国大陆手机号开头的 +86 或 86 前缀以符合阿里云国内短信格式要求。
func normalizeAliyunPhone(raw string) string {
	cleaned := strings.TrimSpace(raw)
	if strings.HasPrefix(cleaned, "+86") && len(cleaned) == 14 {
		return cleaned[3:]
	}
	if strings.HasPrefix(cleaned, "86") && len(cleaned) == 13 && cleaned[2] == '1' {
		return cleaned[2:]
	}
	return cleaned
}
