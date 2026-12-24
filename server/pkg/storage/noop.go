package storage

import (
	"context"
	"fmt"
)

// NoopStorage 在未启用对象存储时提供安全降级实现，确保本地开发与无存储依赖的单测正常启动。
type NoopStorage struct {
	provider   string
	cdnBaseURL string
	keyPrefix  string
	reason     string
}

// NewNoopStorage 创建未启用状态的对象存储占位驱动。
func NewNoopStorage(provider, cdnBaseURL, keyPrefix, reason string) *NoopStorage {
	if provider == "" {
		provider = "noop"
	}
	return &NoopStorage{
		provider:   provider,
		cdnBaseURL: cdnBaseURL,
		keyPrefix:  keyPrefix,
		reason:     reason,
	}
}

// Provider 返回当前占位驱动对应的厂商标识。
func (n *NoopStorage) Provider() string { return n.provider }

// Enabled 恒返回 false，标识对象存储当前未启用。
func (n *NoopStorage) Enabled() bool { return false }

// CDNBaseURL 返回配置的公开 CDN 根域名（即使未启用上传也可单独提供资源域名）。
func (n *NoopStorage) CDNBaseURL() string { return n.cdnBaseURL }

// KeyPrefix 返回全局对象路径前缀。
func (n *NoopStorage) KeyPrefix() string { return n.keyPrefix }

// PresignPut 拒绝签发上传链接并返回 ErrNotConfigured。
func (n *NoopStorage) PresignPut(_ context.Context, _ PresignPutInput) (PresignPutResult, error) {
	return PresignPutResult{}, fmt.Errorf("%w: %s", ErrNotConfigured, n.reason)
}

// PutObject 拒绝写入对象并返回 ErrNotConfigured。
func (n *NoopStorage) PutObject(_ context.Context, _ PutObjectInput) error {
	return fmt.Errorf("%w: %s", ErrNotConfigured, n.reason)
}

// DeleteObject 拒绝删除对象并返回 ErrNotConfigured。
func (n *NoopStorage) DeleteObject(_ context.Context, _ string) error {
	return fmt.Errorf("%w: %s", ErrNotConfigured, n.reason)
}

// PublicURL 按当前配置的 CDN 根域名拼接访问地址。
func (n *NoopStorage) PublicURL(objectKey string) string {
	return joinCDNURL(n.cdnBaseURL, objectKey)
}
