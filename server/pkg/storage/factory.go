package storage

import (
	"log/slog"
	"strings"

	"github.com/google/wire"
	"project.com/conf"
)

// NewFromConfig 按全局 storage.provider 与一级云厂商配置构造统一的 Storage 实例；未启用或配置不全时安全降级为 NoopStorage。
func NewFromConfig(cfg *conf.Configs, logger *slog.Logger) Storage {
	if logger == nil {
		logger = slog.Default()
	}
	if cfg == nil {
		return NewNoopStorage("noop", "", "", "config is nil")
	}
	cdnBaseURL := cfg.EffectiveCDNBaseURL()
	if !cfg.Storage.Enabled {
		return NewNoopStorage(cfg.Storage.Provider, cdnBaseURL, cfg.Storage.KeyPrefix, "storage.enabled is false")
	}
	provider := strings.ToLower(strings.TrimSpace(cfg.Storage.Provider))
	switch provider {
	case "", conf.StorageProviderAliyun:
		driver, err := NewAliyunOSSStorage(cfg.Storage, cfg.Aliyun, cdnBaseURL)
		if err != nil {
			logger.Warn("aliyun oss storage disabled due to incomplete config", "error", err.Error())
			return NewNoopStorage(conf.StorageProviderAliyun, cdnBaseURL, cfg.Storage.KeyPrefix, err.Error())
		}
		return driver
	case conf.StorageProviderVolcengine:
		driver, err := NewVolcengineTOSStorage(cfg.Storage, cfg.Volcengine, cdnBaseURL)
		if err != nil {
			logger.Warn("volcengine tos storage unavailable", "error", err.Error())
			return NewNoopStorage(conf.StorageProviderVolcengine, cdnBaseURL, cfg.Storage.KeyPrefix, err.Error())
		}
		return driver
	default:
		logger.Warn("unknown storage provider, fallback to noop", "provider", provider)
		return NewNoopStorage(provider, cdnBaseURL, cfg.Storage.KeyPrefix, "unknown storage provider")
	}
}

// ProviderSet 导出多云对象存储统一接口供 Wire 依赖注入使用。
var ProviderSet = wire.NewSet(NewFromConfig)
