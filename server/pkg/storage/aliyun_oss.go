package storage

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss/credentials"
	"project.com/conf"
)

// AliyunOSSStorage 基于阿里云官方 Go SDK v2 实现统一 Storage 接口。
type AliyunOSSStorage struct {
	bucket        string
	keyPrefix     string
	cdnBaseURL    string
	defaultExpire time.Duration
	publicClient  *oss.Client
	serverClient  *oss.Client
}

// NewAliyunOSSStorage 按阿里云 OSS 与独立 CDN 配置构造对象存储驱动实例。
func NewAliyunOSSStorage(storageCfg conf.Storage, aliyunCfg conf.Aliyun, cdnBaseURL string) (*AliyunOSSStorage, error) {
	ak, sk := aliyunCfg.EffectiveOSSCredentials()
	region := strings.TrimSpace(aliyunCfg.OSS.Region)
	bucket := strings.TrimSpace(aliyunCfg.OSS.Bucket)
	if ak == "" || sk == "" || region == "" || bucket == "" {
		return nil, fmt.Errorf("%w: aliyun oss requires region, bucket, access_key_id and access_key_secret", ErrNotConfigured)
	}

	publicCfg := buildAliyunSDKConfig(ak, sk, region, aliyunCfg.OSS.Endpoint, false)
	publicClient := oss.NewClient(publicCfg)

	serverClient := publicClient
	if aliyunCfg.OSS.Internal {
		serverClient = oss.NewClient(buildAliyunSDKConfig(ak, sk, region, aliyunCfg.OSS.Endpoint, true))
	}

	expire := storageCfg.SignExpire
	if expire <= 0 {
		expire = 10 * time.Minute
	}
	return &AliyunOSSStorage{
		bucket:        bucket,
		keyPrefix:     storageCfg.KeyPrefix,
		cdnBaseURL:    strings.TrimRight(strings.TrimSpace(cdnBaseURL), "/"),
		defaultExpire: expire,
		publicClient:  publicClient,
		serverClient:  serverClient,
	}, nil
}

// buildAliyunSDKConfig 构造阿里云 OSS SDK v2 客户端配置，支持自定义 Endpoint 与服务端内网模式。
func buildAliyunSDKConfig(ak, sk, region, endpoint string, internal bool) *oss.Config {
	cfg := oss.LoadDefaultConfig().
		WithCredentialsProvider(credentials.NewStaticCredentialsProvider(ak, sk)).
		WithRegion(region)
	if internal {
		cfg = cfg.WithUseInternalEndpoint(true)
	}
	if ep := strings.TrimSpace(endpoint); ep != "" {
		cfg = cfg.WithEndpoint(ep)
	}
	return cfg
}

// Provider 返回当前存储驱动厂商标识 "aliyun"。
func (s *AliyunOSSStorage) Provider() string { return conf.StorageProviderAliyun }

// Enabled 返回 true，表示阿里云 OSS 驱动已就绪。
func (s *AliyunOSSStorage) Enabled() bool { return true }

// CDNBaseURL 返回与 OSS 解耦配置的公开 CDN 根域名。
func (s *AliyunOSSStorage) CDNBaseURL() string { return s.cdnBaseURL }

// KeyPrefix 返回全局对象路径前缀。
func (s *AliyunOSSStorage) KeyPrefix() string { return s.keyPrefix }

// PresignPut 签发面向公网客户端直传的临时 PUT 预签名 URL，并强制绑定 Content-Type。
func (s *AliyunOSSStorage) PresignPut(ctx context.Context, input PresignPutInput) (PresignPutResult, error) {
	objectKey := strings.TrimLeft(strings.TrimSpace(input.ObjectKey), "/")
	if objectKey == "" {
		return PresignPutResult{}, ErrInvalidObjectKey
	}
	expire := input.Expire
	if expire <= 0 {
		expire = s.defaultExpire
	}
	req := &oss.PutObjectRequest{
		Bucket: oss.Ptr(s.bucket),
		Key:    oss.Ptr(objectKey),
	}
	if ct := strings.TrimSpace(input.ContentType); ct != "" {
		req.ContentType = oss.Ptr(ct)
	}
	presigned, err := s.publicClient.Presign(ctx, req, oss.PresignExpires(expire))
	if err != nil {
		return PresignPutResult{}, fmt.Errorf("aliyun oss presign put: %w", err)
	}
	headers := make(map[string]string, len(presigned.SignedHeaders))
	for k, v := range presigned.SignedHeaders {
		headers[k] = v
	}
	if ct := strings.TrimSpace(input.ContentType); ct != "" {
		if _, ok := headers["Content-Type"]; !ok {
			headers["Content-Type"] = ct
		}
	}
	return PresignPutResult{
		Provider:      conf.StorageProviderAliyun,
		ObjectKey:     objectKey,
		UploadURL:     presigned.URL,
		Method:        http.MethodPut,
		Headers:       headers,
		ExpireSeconds: int(expire.Seconds()),
		CDNBaseURL:    s.cdnBaseURL,
	}, nil
}

// PutObject 由服务端直接向阿里云 OSS 写入对象流（可走内网 Endpoint）。
func (s *AliyunOSSStorage) PutObject(ctx context.Context, input PutObjectInput) error {
	objectKey := strings.TrimLeft(strings.TrimSpace(input.ObjectKey), "/")
	if objectKey == "" {
		return ErrInvalidObjectKey
	}
	req := &oss.PutObjectRequest{
		Bucket: oss.Ptr(s.bucket),
		Key:    oss.Ptr(objectKey),
		Body:   input.Body,
	}
	if ct := strings.TrimSpace(input.ContentType); ct != "" {
		req.ContentType = oss.Ptr(ct)
	}
	if _, err := s.serverClient.PutObject(ctx, req); err != nil {
		return fmt.Errorf("aliyun oss put object: %w", err)
	}
	return nil
}

// DeleteObject 从阿里云 OSS 删除指定对象 Key。
func (s *AliyunOSSStorage) DeleteObject(ctx context.Context, objectKey string) error {
	key := strings.TrimLeft(strings.TrimSpace(objectKey), "/")
	if key == "" {
		return ErrInvalidObjectKey
	}
	_, err := s.serverClient.DeleteObject(ctx, &oss.DeleteObjectRequest{
		Bucket: oss.Ptr(s.bucket),
		Key:    oss.Ptr(key),
	})
	if err != nil {
		return fmt.Errorf("aliyun oss delete object: %w", err)
	}
	return nil
}

// PublicURL 按独立配置的 CDN 根域名拼接对象公开访问地址。
func (s *AliyunOSSStorage) PublicURL(objectKey string) string {
	return joinCDNURL(s.cdnBaseURL, objectKey)
}
