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
	tencentSMSService     = "sms"
	tencentSMSAction      = "SendSms"
	tencentSMSVersion     = "2021-01-11"
	tencentSMSContentType = "application/json; charset=utf-8"
)

// TencentSender 基于 Go 标准库原生实现腾讯云短信 V3（TC3-HMAC-SHA256）驱动。
type TencentSender struct {
	secretID             string
	secretKey            string
	sdkAppID             string
	region               string
	endpoint             string
	includeExpireMinutes bool
	timeout              time.Duration
	client               *http.Client
	nowFunc              func() time.Time
}

type tencentSendSMSPayload struct {
	PhoneNumberSet   []string `json:"PhoneNumberSet"`
	SmsSdkAppId      string   `json:"SmsSdkAppId"`
	SignName         string   `json:"SignName"`
	TemplateId       string   `json:"TemplateId"`
	TemplateParamSet []string `json:"TemplateParamSet"`
}

type tencentSendSMSResponse struct {
	Response struct {
		Error *struct {
			Code    string `json:"Code"`
			Message string `json:"Message"`
		} `json:"Error"`
		SendStatusSet []struct {
			SerialNo    string `json:"SerialNo"`
			PhoneNumber string `json:"PhoneNumber"`
			Code        string `json:"Code"`
			Message     string `json:"Message"`
		} `json:"SendStatusSet"`
		RequestId string `json:"RequestId"`
	} `json:"Response"`
}

// NewTencentSender 按全局短信配置与运行环境构建腾讯云短信驱动实例。
func NewTencentSender(cfg conf.SMS, env string) *TencentSender {
	region := strings.TrimSpace(cfg.Tencent.Region)
	if region == "" {
		region = "ap-guangzhou"
	}
	timeout := cfg.HTTPTimeout
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}
	return &TencentSender{
		secretID:             strings.TrimSpace(cfg.Tencent.SecretID),
		secretKey:            strings.TrimSpace(cfg.Tencent.SecretKey),
		sdkAppID:             strings.TrimSpace(cfg.Tencent.SDKAppID),
		region:               region,
		endpoint:             cfg.EffectiveTencentEndpoint(env),
		includeExpireMinutes: cfg.Tencent.IncludeExpireMinutes,
		timeout:              timeout,
		client:               newNoRedirectHTTPClient(timeout),
		nowFunc:              func() time.Time { return time.Now().UTC() },
	}
}

// Provider 返回腾讯云短信通道标识。
func (s *TencentSender) Provider() string {
	return conf.SMSProviderTencent
}

// Send 按腾讯云 TC3-HMAC-SHA256 协议签名并调用 SendSms 接口，双层校验顶层 Error 与 SendStatusSet[0]。
func (s *TencentSender) Send(ctx context.Context, msg Message) (SendResult, error) {
	if err := s.validateSendInput(msg); err != nil {
		return SendResult{}, err
	}
	bodyBytes, err := s.encodeJSONBody(msg)
	if err != nil {
		return SendResult{}, fmt.Errorf("%w: encode tencent sms payload: %v", ErrInvalidMessage, err)
	}
	reqCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	req, err := s.buildSignedRequest(reqCtx, bodyBytes)
	if err != nil {
		return SendResult{}, &GatewayError{
			Provider:  conf.SMSProviderTencent,
			Code:      "SMS_REQUEST_BUILD_FAILED",
			Message:   err.Error(),
			Permanent: true,
			Cause:     err,
		}
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return SendResult{}, &GatewayError{
			Provider:  conf.SMSProviderTencent,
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
			Provider:   conf.SMSProviderTencent,
			Code:       "SMS_HTTP_READ_ERROR",
			Message:    readErr.Error(),
			HTTPStatus: resp.StatusCode,
			Permanent:  false,
			Cause:      readErr,
		}
	}
	return parseTencentResponse(resp.StatusCode, rawBody)
}

// validateSendInput 校验腾讯云短信发送所需的业务字段、签名模板与 SecretId/SecretKey/SdkAppId 完整性。
func (s *TencentSender) validateSendInput(msg Message) error {
	phone := strings.TrimSpace(msg.Phone)
	scene := strings.ToLower(strings.TrimSpace(msg.Scene))
	code := strings.TrimSpace(msg.Code)
	if phone == "" || !sharedmodel.IsValidSmsScene(scene) || code == "" {
		return fmt.Errorf("%w: phone, valid scene, and code are required", ErrInvalidMessage)
	}
	if strings.TrimSpace(msg.SignName) == "" || strings.TrimSpace(msg.TemplateID) == "" {
		return &GatewayError{
			Provider:  conf.SMSProviderTencent,
			Code:      "SMS_TEMPLATE_NOT_CONFIGURED",
			Message:   "signName and templateId are required for tencent sms",
			Permanent: true,
			Cause:     ErrTemplateNotConfigured,
		}
	}
	if s.secretID == "" || s.secretKey == "" || s.sdkAppID == "" {
		return &GatewayError{
			Provider:  conf.SMSProviderTencent,
			Code:      "SMS_CREDENTIALS_NOT_CONFIGURED",
			Message:   "tencent secret_id, secret_key, and sdk_app_id are required",
			Permanent: true,
		}
	}
	return nil
}

// encodeJSONBody 构造腾讯云 SendSms 请求体，自动将国内 11 位手机号补齐为 +86 E.164 格式。
func (s *TencentSender) encodeJSONBody(msg Message) ([]byte, error) {
	params := []string{strings.TrimSpace(msg.Code)}
	if s.includeExpireMinutes {
		params = append(params, strconv.Itoa(expireMinutesFromSeconds(msg.ExpireSeconds)))
	}
	payload := tencentSendSMSPayload{
		PhoneNumberSet:   []string{normalizeTencentPhone(msg.Phone)},
		SmsSdkAppId:      s.sdkAppID,
		SignName:         strings.TrimSpace(msg.SignName),
		TemplateId:       strings.TrimSpace(msg.TemplateID),
		TemplateParamSet: params,
	}
	return json.Marshal(payload)
}

// buildSignedRequest 构造并计算符合腾讯云官方 TC3-HMAC-SHA256 规范的 HTTP POST 请求。
func (s *TencentSender) buildSignedRequest(ctx context.Context, body []byte) (*http.Request, error) {
	targetURL := strings.TrimRight(s.endpoint, "/") + "/"
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	now := s.nowFunc().UTC()
	timestamp := now.Unix()
	dateStr := now.Format("2006-01-02")
	host := parsed.Host
	payloadHash := sha256Hex(body)

	canonicalHeaders := fmt.Sprintf("content-type:%s\nhost:%s\nx-tc-action:%s\n",
		tencentSMSContentType, host, strings.ToLower(tencentSMSAction),
	)
	signedHeaders := "content-type;host;x-tc-action"
	canonicalRequest := fmt.Sprintf("POST\n/\n\n%s\n%s\n%s", canonicalHeaders, signedHeaders, payloadHash)
	credentialScope := fmt.Sprintf("%s/%s/tc3_request", dateStr, tencentSMSService)
	stringToSign := fmt.Sprintf("TC3-HMAC-SHA256\n%d\n%s\n%s", timestamp, credentialScope, sha256Hex([]byte(canonicalRequest)))

	secretDate := hmacSHA256([]byte("TC3"+s.secretKey), dateStr)
	secretService := hmacSHA256(secretDate, tencentSMSService)
	secretSigning := hmacSHA256(secretService, "tc3_request")
	signature := hex.EncodeToString(hmacSHA256(secretSigning, stringToSign))
	authHeader := fmt.Sprintf("TC3-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.secretID, credentialScope, signedHeaders, signature,
	)

	req.Host = host
	req.Header.Set("Content-Type", tencentSMSContentType)
	req.Header.Set("X-TC-Action", tencentSMSAction)
	req.Header.Set("X-TC-Version", tencentSMSVersion)
	req.Header.Set("X-TC-Timestamp", strconv.FormatInt(timestamp, 10))
	req.Header.Set("X-TC-Region", s.region)
	req.Header.Set("Authorization", authHeader)
	return req, nil
}

// parseTencentResponse 双层校验腾讯云 Response.Error 与 Response.SendStatusSet[0].Code，仅 "Ok" 视为成功。
func parseTencentResponse(statusCode int, rawBody []byte) (SendResult, error) {
	var parsed tencentSendSMSResponse
	_ = json.Unmarshal(rawBody, &parsed)
	reqID := strings.TrimSpace(parsed.Response.RequestId)

	if parsed.Response.Error != nil && strings.TrimSpace(parsed.Response.Error.Code) != "" {
		code := strings.TrimSpace(parsed.Response.Error.Code)
		return SendResult{}, &GatewayError{
			Provider:          conf.SMSProviderTencent,
			Code:              code,
			Message:           strings.TrimSpace(parsed.Response.Error.Message),
			HTTPStatus:        statusCode,
			ProviderRequestID: reqID,
			Permanent:         classifyTencentPermanentError(statusCode, code),
		}
	}
	if statusCode < 200 || statusCode >= 300 {
		code := fmt.Sprintf("HTTP_%d", statusCode)
		return SendResult{}, &GatewayError{
			Provider:          conf.SMSProviderTencent,
			Code:              code,
			Message:           strings.TrimSpace(string(rawBody)),
			HTTPStatus:        statusCode,
			ProviderRequestID: reqID,
			Permanent:         classifyTencentPermanentError(statusCode, code),
		}
	}
	if len(parsed.Response.SendStatusSet) == 0 {
		return SendResult{}, &GatewayError{
			Provider:          conf.SMSProviderTencent,
			Code:              "SMS_EMPTY_STATUS_SET",
			Message:           "tencent sms response missing SendStatusSet",
			HTTPStatus:        statusCode,
			ProviderRequestID: reqID,
			Permanent:         false,
		}
	}
	first := parsed.Response.SendStatusSet[0]
	if strings.TrimSpace(first.Code) == "Ok" {
		return SendResult{
			Provider:          conf.SMSProviderTencent,
			ProviderRequestID: reqID,
			ProviderSerialNo:  strings.TrimSpace(first.SerialNo),
		}, nil
	}
	code := strings.TrimSpace(first.Code)
	if code == "" {
		code = "SMS_UNKNOWN_STATUS"
	}
	return SendResult{}, &GatewayError{
		Provider:          conf.SMSProviderTencent,
		Code:              code,
		Message:           strings.TrimSpace(first.Message),
		HTTPStatus:        statusCode,
		ProviderRequestID: reqID,
		ProviderSerialNo:  strings.TrimSpace(first.SerialNo),
		Permanent:         classifyTencentPermanentError(statusCode, code),
	}
}

// classifyTencentPermanentError 依据腾讯云错误码与 HTTP 状态判定是否为不可重试的永久错误。
func classifyTencentPermanentError(httpStatus int, code string) bool {
	if httpStatus == http.StatusRequestTimeout || httpStatus == http.StatusTooManyRequests || httpStatus >= http.StatusInternalServerError {
		return false
	}
	cleaned := strings.TrimSpace(code)
	upper := strings.ToUpper(cleaned)
	switch {
	case strings.HasPrefix(upper, "INTERNALERROR"),
		strings.HasPrefix(upper, "REQUESTLIMITEXCEEDED"),
		strings.HasPrefix(upper, "RESOURCEUNAVAILABLE"),
		strings.Contains(upper, "TIMEOUT"),
		strings.Contains(upper, "SMSSENDTIMEOUT"):
		return false
	case strings.HasPrefix(upper, "AUTHFAILURE."),
		strings.HasPrefix(upper, "UNAUTHORIZEDOPERATION"),
		strings.HasPrefix(upper, "INVALIDPARAMETER"),
		strings.HasPrefix(upper, "MISSINGPARAMETER"),
		strings.HasPrefix(upper, "FAILEDOPERATION.SIGNATURE"),
		strings.HasPrefix(upper, "FAILEDOPERATION.TEMPLATE"),
		strings.HasPrefix(upper, "FAILEDOPERATION.INSUFFICIENTBALANCE"),
		strings.HasPrefix(upper, "FAILEDOPERATION.PHONENUMBER"),
		strings.HasPrefix(upper, "FAILEDOPERATION.CONTAINSENSITIVEWORD"),
		strings.HasPrefix(upper, "LIMITEXCEEDED.PHONENUMBER"),
		strings.HasPrefix(upper, "FAILEDOPERATION.FAILRESOLVEPACKET"):
		return true
	case httpStatus >= 400 && httpStatus < 500:
		return true
	default:
		return true
	}
}

// normalizeTencentPhone 将国内 11 位或 86 开头手机号规范化为腾讯云要求的 E.164（+86...）格式。
func normalizeTencentPhone(raw string) string {
	cleaned := strings.TrimSpace(raw)
	if strings.HasPrefix(cleaned, "+") {
		return cleaned
	}
	if len(cleaned) == 11 && cleaned[0] == '1' {
		return "+86" + cleaned
	}
	if len(cleaned) == 13 && strings.HasPrefix(cleaned, "86") && cleaned[2] == '1' {
		return "+" + cleaned
	}
	return cleaned
}
