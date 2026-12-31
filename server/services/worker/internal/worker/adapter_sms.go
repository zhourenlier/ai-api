package worker

import (
	"context"
	"log/slog"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/worker/consumer/handlers"
)

const smsSettingCacheTTL = 5 * time.Minute

// productSMSStoreAdapter 将产品子库短信设置（含 Redis 5m 读穿缓存）与 sms_send_logs 写入适配为 Worker 窄接口。
type productSMSStoreAdapter struct {
	products *defaultdata.ProductProvider
	manager  *productdata.ProductDBManager
	cache    *redisx.Cache
	logger   *slog.Logger
}

// LoadProductSMSSetting 优先从 Redis 读取产品短信签名与模板覆盖配置，未命中或缓存异常时回源产品子库。
func (a *productSMSStoreAdapter) LoadProductSMSSetting(ctx context.Context, productID int) (sharedmodel.SMSSetting, error) {
	if productID <= 0 {
		return sharedmodel.DefaultSMSSetting(), nil
	}
	loaded, _, err := redisx.GetOrLoad(ctx, a.cache, rediskeys.ProductSetting(productID, sharedmodel.SettingKeySMS), redisx.CacheOptions{
		TTL: smsSettingCacheTTL,
	}, func(loadCtx context.Context) (sharedmodel.SMSSetting, bool, error) {
		db, openErr := resolveReadyProductDB(loadCtx, a.products, a.manager, productID)
		if openErr != nil {
			return sharedmodel.SMSSetting{}, false, openErr
		}
		setting, getErr := db.Settings().GetSMS(loadCtx)
		if getErr != nil {
			return sharedmodel.SMSSetting{}, false, getErr
		}
		return setting, true, nil
	})
	if err != nil {
		return sharedmodel.SMSSetting{}, err
	}
	return sharedmodel.NormalizeSMSSetting(loaded), nil
}

// RecordSMSSendLog 向目标产品子库 sms_send_logs 按月分区表写入单次脱敏短信投递流水。
func (a *productSMSStoreAdapter) RecordSMSSendLog(ctx context.Context, productID int, input handlers.SMSSendLogInput) error {
	db, err := resolveReadyProductDB(ctx, a.products, a.manager, productID)
	if err != nil {
		return err
	}
	_, err = db.SMSSendLogs().Create(ctx, productdata.SMSSendLogCreateInput{
		MessageID:         input.MessageID,
		CorrelationID:     input.CorrelationID,
		Phone:             input.Phone,
		Scene:             input.Scene,
		Provider:          input.Provider,
		SignName:          input.SignName,
		TemplateID:        input.TemplateID,
		Status:            input.Status,
		RetryCount:        input.RetryCount,
		DurationMS:        input.DurationMS,
		ProviderRequestID: input.ProviderRequestID,
		ProviderSerialNo:  input.ProviderSerialNo,
		ErrorCode:         input.ErrorCode,
		ErrorMessage:      input.ErrorMessage,
		CreatedAt:         input.CreatedAt,
	})
	return err
}
