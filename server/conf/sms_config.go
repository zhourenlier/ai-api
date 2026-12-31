package conf

import (
	"strings"
	"time"
)

const (
	// SMSProviderLog 表示默认日志桩短信通道（不调用外部网关，仅记录结构化验证码日志）。
	SMSProviderLog = "log"
	// SMSProviderAliyun 表示阿里云真实短信网关通道（ACS3-HMAC-SHA256）。
	SMSProviderAliyun = "aliyun"
	// SMSProviderTencent 表示腾讯云真实短信网关通道（TC3-HMAC-SHA256）。
	SMSProviderTencent = "tencent"

	// DefaultAliyunSMSEndpoint 表示阿里云短信官方 HTTPS 网关域名。
	DefaultAliyunSMSEndpoint = "https://dysmsapi.aliyuncs.com"
	// DefaultTencentSMSEndpoint 表示腾讯云短信官方 HTTPS 网关域名。
	DefaultTencentSMSEndpoint = "https://sms.tencentcloudapi.com"
)

// SMSSceneConfig 描述单个短信业务场景（如 login / bind）的全局默认模板编码与可选独立签名。
type SMSSceneConfig struct {
	TemplateID string `yaml:"template_id" mapstructure:"template_id"`
	SignName   string `yaml:"sign_name" mapstructure:"sign_name"`
}

// SMSScenesConfig 聚合所有受支持短信业务场景的全局默认签名与模板配置。
type SMSScenesConfig struct {
	Login SMSSceneConfig `yaml:"login" mapstructure:"login"`
	Bind  SMSSceneConfig `yaml:"bind" mapstructure:"bind"`
}

// AliyunSMSConfig 描述阿里云短信网关的接入凭证、区域、模板参数键与可选测试 Endpoint 覆盖。
type AliyunSMSConfig struct {
	AccessKeyID      string `yaml:"access_key_id" mapstructure:"access_key_id"`
	AccessKeySecret  string `yaml:"access_key_secret" mapstructure:"access_key_secret"`
	Region           string `yaml:"region" mapstructure:"region"`
	Endpoint         string `yaml:"endpoint" mapstructure:"endpoint"`
	CodeParamKey     string `yaml:"code_param_key" mapstructure:"code_param_key"`
	ExpireMinutesKey string `yaml:"expire_minutes_key" mapstructure:"expire_minutes_key"`
}

// TencentSMSConfig 描述腾讯云短信网关的接入凭证、应用 ID、区域、有效期参数开关与可选测试 Endpoint 覆盖。
type TencentSMSConfig struct {
	SecretID             string `yaml:"secret_id" mapstructure:"secret_id"`
	SecretKey            string `yaml:"secret_key" mapstructure:"secret_key"`
	SDKAppID             string `yaml:"sdk_app_id" mapstructure:"sdk_app_id"`
	Region               string `yaml:"region" mapstructure:"region"`
	Endpoint             string `yaml:"endpoint" mapstructure:"endpoint"`
	IncludeExpireMinutes bool   `yaml:"include_expire_minutes" mapstructure:"include_expire_minutes"`
}

// SMS 描述统一短信发送通道、双云驱动配置、场景模板、验证码有效期、防刷冷却与日志打印开关配置。
type SMS struct {
	Provider           string           `yaml:"provider" mapstructure:"provider"`
	HTTPTimeout        time.Duration    `yaml:"http_timeout" mapstructure:"http_timeout"`
	SignName           string           `yaml:"sign_name" mapstructure:"sign_name"`
	Scenes             SMSScenesConfig  `yaml:"scenes" mapstructure:"scenes"`
	Aliyun             AliyunSMSConfig  `yaml:"aliyun" mapstructure:"aliyun"`
	Tencent            TencentSMSConfig `yaml:"tencent" mapstructure:"tencent"`
	CodeLength         int              `yaml:"code_length" mapstructure:"code_length"`
	CodeTTL            time.Duration    `yaml:"code_ttl" mapstructure:"code_ttl"`
	ResendCooldown     time.Duration    `yaml:"resend_cooldown" mapstructure:"resend_cooldown"`
	MaxVerifyAttempts  int              `yaml:"max_verify_attempts" mapstructure:"max_verify_attempts"`
	DailyLimitPerPhone int              `yaml:"daily_limit_per_phone" mapstructure:"daily_limit_per_phone"`
	LogCodeEnabled     *bool            `yaml:"log_code_enabled" mapstructure:"log_code_enabled"`
}

// IsLogCodeEnabled 返回是否在消费下发日志中输出明文验证码（未显式配置时默认开启，便于开发联调）。
func (s SMS) IsLogCodeEnabled() bool {
	return s.LogCodeEnabled == nil || *s.LogCodeEnabled
}

// SceneConfig 按标准化业务场景名返回对应的全局默认场景签名与模板配置。
func (s SMS) SceneConfig(scene string) SMSSceneConfig {
	switch strings.ToLower(strings.TrimSpace(scene)) {
	case "login":
		return s.Scenes.Login
	case "bind":
		return s.Scenes.Bind
	default:
		return SMSSceneConfig{}
	}
}

// EffectiveAliyunCredentials 返回阿里云短信生效的 AK/SK，子配置留空时自动继承一级 aliyun 凭证。
func (s SMS) EffectiveAliyunCredentials(top Aliyun) (accessKeyID, accessKeySecret string) {
	accessKeyID = strings.TrimSpace(s.Aliyun.AccessKeyID)
	if accessKeyID == "" {
		accessKeyID = strings.TrimSpace(top.AccessKeyID)
	}
	accessKeySecret = strings.TrimSpace(s.Aliyun.AccessKeySecret)
	if accessKeySecret == "" {
		accessKeySecret = strings.TrimSpace(top.AccessKeySecret)
	}
	return accessKeyID, accessKeySecret
}

// EffectiveAliyunEndpoint 返回阿里云短信实际生效的网关地址；生产环境始终强制使用官方 HTTPS 域名。
func (s SMS) EffectiveAliyunEndpoint(env string) string {
	return resolveSMSEndpoint(env, s.Aliyun.Endpoint, DefaultAliyunSMSEndpoint)
}

// EffectiveTencentEndpoint 返回腾讯云短信实际生效的网关地址；生产环境始终强制使用官方 HTTPS 域名。
func (s SMS) EffectiveTencentEndpoint(env string) string {
	return resolveSMSEndpoint(env, s.Tencent.Endpoint, DefaultTencentSMSEndpoint)
}

// resolveSMSEndpoint 按运行环境解析短信网关地址，生产环境忽略任何自定义 Endpoint 覆盖以防误连测试桩。
func resolveSMSEndpoint(env, configured, official string) string {
	normalizedEnv := strings.ToLower(strings.TrimSpace(env))
	if normalizedEnv == "prod" || normalizedEnv == "production" {
		return official
	}
	custom := strings.TrimRight(strings.TrimSpace(configured), "/")
	if custom == "" {
		return official
	}
	if !strings.HasPrefix(custom, "http://") && !strings.HasPrefix(custom, "https://") {
		return "https://" + custom
	}
	return custom
}

// applySMSDefaults 填充统一短信发送、双云驱动与验证码核验的安全默认参数。
func applySMSDefaults(sms *SMS) {
	if sms == nil {
		return
	}
	sms.Provider = strings.ToLower(strings.TrimSpace(sms.Provider))
	if sms.Provider == "" {
		sms.Provider = SMSProviderLog
	}
	if sms.HTTPTimeout <= 0 {
		sms.HTTPTimeout = 5 * time.Second
	}
	sms.SignName = strings.TrimSpace(sms.SignName)
	sms.Scenes.Login.TemplateID = strings.TrimSpace(sms.Scenes.Login.TemplateID)
	sms.Scenes.Login.SignName = strings.TrimSpace(sms.Scenes.Login.SignName)
	sms.Scenes.Bind.TemplateID = strings.TrimSpace(sms.Scenes.Bind.TemplateID)
	sms.Scenes.Bind.SignName = strings.TrimSpace(sms.Scenes.Bind.SignName)

	sms.Aliyun.AccessKeyID = strings.TrimSpace(sms.Aliyun.AccessKeyID)
	sms.Aliyun.AccessKeySecret = strings.TrimSpace(sms.Aliyun.AccessKeySecret)
	sms.Aliyun.Region = strings.TrimSpace(sms.Aliyun.Region)
	if sms.Aliyun.Region == "" {
		sms.Aliyun.Region = "cn-hangzhou"
	}
	sms.Aliyun.Endpoint = strings.TrimSpace(sms.Aliyun.Endpoint)
	sms.Aliyun.CodeParamKey = strings.TrimSpace(sms.Aliyun.CodeParamKey)
	if sms.Aliyun.CodeParamKey == "" {
		sms.Aliyun.CodeParamKey = "code"
	}
	sms.Aliyun.ExpireMinutesKey = strings.TrimSpace(sms.Aliyun.ExpireMinutesKey)

	sms.Tencent.SecretID = strings.TrimSpace(sms.Tencent.SecretID)
	sms.Tencent.SecretKey = strings.TrimSpace(sms.Tencent.SecretKey)
	sms.Tencent.SDKAppID = strings.TrimSpace(sms.Tencent.SDKAppID)
	sms.Tencent.Region = strings.TrimSpace(sms.Tencent.Region)
	if sms.Tencent.Region == "" {
		sms.Tencent.Region = "ap-guangzhou"
	}
	sms.Tencent.Endpoint = strings.TrimSpace(sms.Tencent.Endpoint)

	if sms.CodeLength < 4 || sms.CodeLength > 8 {
		sms.CodeLength = 6
	}
	if sms.CodeTTL <= 0 {
		sms.CodeTTL = 5 * time.Minute
	}
	if sms.ResendCooldown <= 0 {
		sms.ResendCooldown = 60 * time.Second
	}
	if sms.MaxVerifyAttempts <= 0 {
		sms.MaxVerifyAttempts = 5
	}
	if sms.DailyLimitPerPhone <= 0 {
		sms.DailyLimitPerPhone = 20
	}
	if sms.LogCodeEnabled == nil {
		enabled := true
		sms.LogCodeEnabled = &enabled
	}
}
