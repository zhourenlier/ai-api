package biz

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"project.com/conf"
	"project.com/pkg/storage"
	"project.com/services/api/model"
)

const (
	// UploadCategoryAvatar 表示用户头像上传分类，对应存储路径前缀 avatars/<productKey>/<userID>/...。
	UploadCategoryAvatar = "avatar"
)

var avatarAllowedMIMEs = map[string]string{
	"image/jpeg": "jpg",
	"image/jpg":  "jpg",
	"image/png":  "png",
	"image/webp": "webp",
	"image/gif":  "gif",
}

// StorageUsecase 负责校验上传分类、MIME 白名单与大小限制，并经多云 storage.Storage 签发客户端直传 PUT 预签名 URL。
type StorageUsecase struct {
	cfg   *conf.Configs
	store storage.Storage
}

// NewStorageUsecase 创建用户端对象存储直传签名业务用例。
func NewStorageUsecase(cfg *conf.Configs, store storage.Storage) *StorageUsecase {
	return &StorageUsecase{cfg: cfg, store: store}
}

// CreateUploadSign 为已登录用户签发限时对象存储直传 PUT 预签名 URL 与规范对象 Key。
func (u *StorageUsecase) CreateUploadSign(
	ctx context.Context,
	target model.ProductTarget,
	userID int,
	input model.UploadSignInput,
) (model.UploadSignResult, error) {
	if userID <= 0 {
		return model.UploadSignResult{}, model.NewError(model.ErrorUnauthorized, "UNAUTHORIZED", "请先登录后再上传文件")
	}
	if u.store == nil || !u.store.Enabled() {
		return model.UploadSignResult{}, model.NewError(model.ErrorUnavailable, "STORAGE_NOT_CONFIGURED", "对象存储服务尚未启用，请联系管理员配置")
	}
	category := strings.ToLower(strings.TrimSpace(input.Category))
	if category == "" {
		category = UploadCategoryAvatar
	}
	contentType := strings.ToLower(strings.TrimSpace(input.ContentType))
	dirSegment, ext, err := resolveUploadPolicy(category, contentType)
	if err != nil {
		return model.UploadSignResult{}, err
	}
	maxSize := u.maxUploadSize()
	if input.Size <= 0 || input.Size > maxSize {
		return model.UploadSignResult{}, model.NewError(
			model.ErrorInvalid,
			"INVALID_FILE_SIZE",
			fmt.Sprintf("文件大小必须在 1 字节至 %d MB 之间", maxSize/(1024*1024)),
		)
	}

	objectKey := storage.BuildObjectKey(u.store.KeyPrefix(), dirSegment, target.Key, userID, ext)
	signed, err := u.store.PresignPut(ctx, storage.PresignPutInput{
		ObjectKey:   objectKey,
		ContentType: contentType,
		Expire:      u.cfg.Storage.SignExpire,
	})
	if err != nil {
		if errors.Is(err, storage.ErrNotConfigured) {
			return model.UploadSignResult{}, model.NewError(model.ErrorUnavailable, "STORAGE_NOT_CONFIGURED", "对象存储服务尚未启用，请联系管理员配置")
		}
		return model.UploadSignResult{}, model.WrapError(model.ErrorInternal, "STORAGE_SIGN_FAILED", "生成上传签名失败，请稍后重试", err)
	}
	return model.UploadSignResult{
		Provider:      signed.Provider,
		ObjectKey:     signed.ObjectKey,
		UploadURL:     signed.UploadURL,
		Method:        signed.Method,
		Headers:       signed.Headers,
		ExpireSeconds: signed.ExpireSeconds,
		CDNBaseURL:    signed.CDNBaseURL,
	}, nil
}

// maxUploadSize 返回当前配置的单文件上传字节数上限，缺省为 5MB。
func (u *StorageUsecase) maxUploadSize() int64 {
	if u.cfg != nil && u.cfg.Storage.MaxUploadSize > 0 {
		return u.cfg.Storage.MaxUploadSize
	}
	return 5 * 1024 * 1024
}

// resolveUploadPolicy 按上传业务分类校验允许的 MIME 类型并返回目录段与安全文件扩展名。
func resolveUploadPolicy(category, contentType string) (dirSegment string, ext string, err error) {
	switch category {
	case UploadCategoryAvatar:
		ext, ok := avatarAllowedMIMEs[contentType]
		if !ok {
			return "", "", model.NewError(model.ErrorInvalid, "INVALID_FILE_TYPE", "头像仅支持 jpg、png、webp、gif 格式图片")
		}
		return "avatars", ext, nil
	default:
		return "", "", model.NewError(model.ErrorInvalid, "INVALID_UPLOAD_CATEGORY", "不支持的上传文件分类")
	}
}
