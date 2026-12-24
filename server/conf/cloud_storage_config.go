package conf

import (
	"strings"
	"time"
)

const (
	// StorageProviderAliyun 表示阿里云 OSS 对象存储驱动。
	StorageProviderAliyun = "aliyun"
	// StorageProviderVolcengine 表示字节跳动火山引擎 TOS 对象存储驱动（预留扩展）。
	StorageProviderVolcengine = "volcengine"
)

// Storage 描述厂商无关的对象存储业务策略与当前激活的存储/CDN 云厂商标识。
type Storage struct {
	Enabled       bool          `yaml:"enabled" mapstructure:"enabled"`
	Provider      string        `yaml:"provider" mapstructure:"provider"`
	CDNProvider   string        `yaml:"cdn_provider" mapstructure:"cdn_provider"`
	KeyPrefix     string        `yaml:"key_prefix" mapstructure:"key_prefix"`
	SignExpire    time.Duration `yaml:"sign_expire" mapstructure:"sign_expire"`
	MaxUploadSize int64         `yaml:"max_upload_size" mapstructure:"max_upload_size"`
}

// CloudCDN 描述云厂商 CDN 公开访问域名及可选 URL 鉴权密钥配置（与对象存储源站职责解耦）。
type CloudCDN struct {
	Domain  string `yaml:"domain" mapstructure:"domain"`
	AuthKey string `yaml:"auth_key" mapstructure:"auth_key"`
}

// AliyunOSS 描述阿里云 OSS 源站存储桶、区域与可选独立子账号凭证。
type AliyunOSS struct {
	Region          string `yaml:"region" mapstructure:"region"`
	Endpoint        string `yaml:"endpoint" mapstructure:"endpoint"`
	Internal        bool   `yaml:"internal" mapstructure:"internal"`
	Bucket          string `yaml:"bucket" mapstructure:"bucket"`
	AccessKeyID     string `yaml:"access_key_id" mapstructure:"access_key_id"`
	AccessKeySecret string `yaml:"access_key_secret" mapstructure:"access_key_secret"`
}

// Aliyun 作为一级云厂商配置聚合阿里云公共凭证以及彼此解耦的 OSS 与 CDN 配置。
type Aliyun struct {
	AccessKeyID     string    `yaml:"access_key_id" mapstructure:"access_key_id"`
	AccessKeySecret string    `yaml:"access_key_secret" mapstructure:"access_key_secret"`
	OSS             AliyunOSS `yaml:"oss" mapstructure:"oss"`
	CDN             CloudCDN  `yaml:"cdn" mapstructure:"cdn"`
}

// EffectiveOSSCredentials 返回阿里云 OSS 实际生效的 AK/SK（子服务未单独配置时自动继承一级 aliyun 凭证）。
func (a Aliyun) EffectiveOSSCredentials() (accessKeyID, accessKeySecret string) {
	accessKeyID = strings.TrimSpace(a.OSS.AccessKeyID)
	if accessKeyID == "" {
		accessKeyID = strings.TrimSpace(a.AccessKeyID)
	}
	accessKeySecret = strings.TrimSpace(a.OSS.AccessKeySecret)
	if accessKeySecret == "" {
		accessKeySecret = strings.TrimSpace(a.AccessKeySecret)
	}
	return accessKeyID, accessKeySecret
}

// VolcengineTOS 描述字节跳动火山引擎 TOS 源站存储桶与区域配置（预留扩展）。
type VolcengineTOS struct {
	Region          string `yaml:"region" mapstructure:"region"`
	Endpoint        string `yaml:"endpoint" mapstructure:"endpoint"`
	Bucket          string `yaml:"bucket" mapstructure:"bucket"`
	AccessKeyID     string `yaml:"access_key_id" mapstructure:"access_key_id"`
	AccessKeySecret string `yaml:"access_key_secret" mapstructure:"access_key_secret"`
}

// Volcengine 作为一级云厂商配置预留字节跳动火山引擎公共凭证、TOS 与 CDN 配置。
type Volcengine struct {
	AccessKeyID     string        `yaml:"access_key_id" mapstructure:"access_key_id"`
	AccessKeySecret string        `yaml:"access_key_secret" mapstructure:"access_key_secret"`
	TOS             VolcengineTOS `yaml:"tos" mapstructure:"tos"`
	CDN             CloudCDN      `yaml:"cdn" mapstructure:"cdn"`
}

// EffectiveTOSCredentials 返回字节火山引擎 TOS 实际生效的 AK/SK（留空自动继承一级 volcengine 凭证）。
func (v Volcengine) EffectiveTOSCredentials() (accessKeyID, accessKeySecret string) {
	accessKeyID = strings.TrimSpace(v.TOS.AccessKeyID)
	if accessKeyID == "" {
		accessKeyID = strings.TrimSpace(v.AccessKeyID)
	}
	accessKeySecret = strings.TrimSpace(v.TOS.AccessKeySecret)
	if accessKeySecret == "" {
		accessKeySecret = strings.TrimSpace(v.AccessKeySecret)
	}
	return accessKeyID, accessKeySecret
}

// EffectiveCDNBaseURL 按 storage.cdn_provider 返回当前对外分发资源的规范 CDN 根域名（无末尾斜杠）。
func (c *Configs) EffectiveCDNBaseURL() string {
	if c == nil {
		return ""
	}
	cdnProvider := strings.ToLower(strings.TrimSpace(c.Storage.CDNProvider))
	if cdnProvider == "" {
		cdnProvider = strings.ToLower(strings.TrimSpace(c.Storage.Provider))
	}
	switch cdnProvider {
	case StorageProviderVolcengine:
		return strings.TrimRight(strings.TrimSpace(c.Volcengine.CDN.Domain), "/")
	default:
		return strings.TrimRight(strings.TrimSpace(c.Aliyun.CDN.Domain), "/")
	}
}

// applyStorageAndCloudDefaults 填充对象存储、云厂商与全局 url_vars 的默认安全值并清洗首尾空白。
func applyStorageAndCloudDefaults(cfg *Configs) {
	if cfg == nil {
		return
	}
	cfg.Storage.Provider = strings.ToLower(strings.TrimSpace(cfg.Storage.Provider))
	if cfg.Storage.Provider == "" {
		cfg.Storage.Provider = StorageProviderAliyun
	}
	cfg.Storage.CDNProvider = strings.ToLower(strings.TrimSpace(cfg.Storage.CDNProvider))
	if cfg.Storage.CDNProvider == "" {
		cfg.Storage.CDNProvider = cfg.Storage.Provider
	}
	cfg.Storage.KeyPrefix = strings.Trim(strings.TrimSpace(cfg.Storage.KeyPrefix), "/")
	if cfg.Storage.SignExpire <= 0 {
		cfg.Storage.SignExpire = 10 * time.Minute
	}
	if cfg.Storage.MaxUploadSize <= 0 {
		cfg.Storage.MaxUploadSize = 5 * 1024 * 1024
	}

	cfg.Aliyun.OSS.Region = strings.TrimSpace(cfg.Aliyun.OSS.Region)
	cfg.Aliyun.OSS.Endpoint = strings.TrimSpace(cfg.Aliyun.OSS.Endpoint)
	cfg.Aliyun.OSS.Bucket = strings.TrimSpace(cfg.Aliyun.OSS.Bucket)
	cfg.Aliyun.CDN.Domain = strings.TrimRight(strings.TrimSpace(cfg.Aliyun.CDN.Domain), "/")

	cfg.Volcengine.TOS.Region = strings.TrimSpace(cfg.Volcengine.TOS.Region)
	cfg.Volcengine.TOS.Endpoint = strings.TrimSpace(cfg.Volcengine.TOS.Endpoint)
	cfg.Volcengine.TOS.Bucket = strings.TrimSpace(cfg.Volcengine.TOS.Bucket)
	cfg.Volcengine.CDN.Domain = strings.TrimRight(strings.TrimSpace(cfg.Volcengine.CDN.Domain), "/")

	if len(cfg.URLVars) > 0 {
		cleaned := make(map[string]string, len(cfg.URLVars))
		for k, v := range cfg.URLVars {
			key := strings.TrimSpace(k)
			if key == "" {
				continue
			}
			cleaned[key] = strings.TrimRight(strings.TrimSpace(v), "/")
		}
		cfg.URLVars = cleaned
	}
}
