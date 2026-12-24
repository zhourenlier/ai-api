// Package storage 提供厂商无关的多云对象存储统一接口、标准对象 Key 构造器及阿里云 OSS / 预留字节 TOS 驱动实现。
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrNotConfigured 表示当前环境未启用对象存储或缺少必要存储桶/凭证配置。
	ErrNotConfigured = errors.New("object storage is not configured")
	// ErrUnsupportedProvider 表示配置了当前尚未实现的云存储驱动标识。
	ErrUnsupportedProvider = errors.New("unsupported object storage provider")
	// ErrInvalidObjectKey 表示传入的对象 Key 为空或包含非法路径片段。
	ErrInvalidObjectKey = errors.New("invalid object storage key")
)

// PresignPutInput 描述签发客户端直传 PUT 预签名 URL 的标准输入参数。
type PresignPutInput struct {
	ObjectKey   string
	ContentType string
	Expire      time.Duration
}

// PresignPutResult 描述签发给前端直传对象存储的标准签名结果。
type PresignPutResult struct {
	Provider      string            `json:"provider"`
	ObjectKey     string            `json:"objectKey"`
	UploadURL     string            `json:"uploadUrl"`
	Method        string            `json:"method"`
	Headers       map[string]string `json:"headers"`
	ExpireSeconds int               `json:"expireSeconds"`
	CDNBaseURL    string            `json:"cdnBaseUrl"`
}

// PutObjectInput 描述服务端直接上传对象流的标准输入参数（供后端导出/转存等场景复用）。
type PutObjectInput struct {
	ObjectKey   string
	Body        io.Reader
	ContentType string
}

// Storage 定义全系统统一的多云对象存储抽象接口，业务层仅依赖本接口，与阿里云/字节等具体厂商解耦。
type Storage interface {
	Provider() string
	Enabled() bool
	CDNBaseURL() string
	KeyPrefix() string
	PresignPut(ctx context.Context, input PresignPutInput) (PresignPutResult, error)
	PutObject(ctx context.Context, input PutObjectInput) error
	DeleteObject(ctx context.Context, objectKey string) error
	PublicURL(objectKey string) string
}

// BuildObjectKey 按全系统统一目录规范构造相对对象 Key：<prefix>/<category>/<productKey>/<ownerID>/<yyyyMMdd>_<uuid12>.<ext>。
func BuildObjectKey(prefix, category, productKey string, ownerID int, ext string) string {
	cleanPrefix := strings.Trim(strings.TrimSpace(prefix), "/")
	cleanCategory := strings.Trim(strings.TrimSpace(category), "/")
	if cleanCategory == "" {
		cleanCategory = "misc"
	}
	cleanProduct := strings.Trim(strings.TrimSpace(productKey), "/")
	if cleanProduct == "" {
		cleanProduct = "common"
	}
	cleanExt := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
	uid := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	fileName := fmt.Sprintf("%s_%s", time.Now().UTC().Format("20060102"), uid)
	if cleanExt != "" {
		fileName += "." + cleanExt
	}
	parts := make([]string, 0, 5)
	if cleanPrefix != "" {
		parts = append(parts, cleanPrefix)
	}
	parts = append(parts, cleanCategory, cleanProduct, fmt.Sprintf("%d", ownerID), fileName)
	return path.Join(parts...)
}

// joinCDNURL 将已规范化的 CDN 根域名与纯对象 Key 拼接为完整访问地址。
func joinCDNURL(cdnBaseURL, objectKey string) string {
	base := strings.TrimRight(strings.TrimSpace(cdnBaseURL), "/")
	key := strings.TrimLeft(strings.TrimSpace(objectKey), "/")
	if base == "" || key == "" {
		return ""
	}
	return base + "/" + key
}
