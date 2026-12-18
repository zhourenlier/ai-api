package biz

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"project.com/pkg/messaging"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

var adminSourceNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`)

// SourceUsecase 负责管理端按当前所选产品 ID 维护推广渠道、查询每日闭环汇总与设备事件明细日志。
type SourceUsecase struct {
	sources repository.SourceRepository
	cache   *redisx.Cache
	locker  *redisx.Locker
}

// NewSourceUsecase 创建管理端推广渠道与事件统计业务用例。
func NewSourceUsecase(sources repository.SourceRepository, cache *redisx.Cache, locker *redisx.Locker) *SourceUsecase {
	return &SourceUsecase{sources: sources, cache: cache, locker: locker}
}

// ListSources 分页查询当前所选产品子库中的推广渠道列表。
func (u *SourceUsecase) ListSources(ctx context.Context, productID int, keyword string, page model.Page) ([]model.Source, int, error) {
	return u.sources.ListSources(ctx, productID, strings.TrimSpace(keyword), page.Normalize())
}

// CreateSource 校验渠道名格式后在当前产品子库新增推广渠道，成功后主动失效 Redis 渠道白名单缓存。
func (u *SourceUsecase) CreateSource(ctx context.Context, productID int, rawName string) (model.Source, error) {
	name := strings.TrimSpace(rawName)
	if !adminSourceNamePattern.MatchString(name) {
		return model.Source{}, model.NewError(model.ErrorInvalid, "INVALID_SOURCE", "渠道名称仅允许 1~40 位字母、数字、下划线或短横线")
	}
	var created model.Source
	createFn := func(opCtx context.Context) error {
		saved, err := u.sources.CreateSource(opCtx, productID, name)
		if err != nil {
			return err
		}
		created = saved
		return nil
	}
	if u.locker != nil {
		err := u.locker.WithLock(ctx, rediskeys.LockSourceCreate(productID, name), redisx.LockOptions{TTL: 10 * time.Second}, createFn)
		if errors.Is(err, redisx.ErrLockNotAcquired) {
			return model.Source{}, model.NewError(model.ErrorConflict, "SOURCE_CREATE_IN_PROGRESS", "相同渠道正在创建中，请勿重复提交")
		}
		if err != nil {
			return model.Source{}, err
		}
	} else if err := createFn(ctx); err != nil {
		return model.Source{}, err
	}
	u.invalidateSourceCache(ctx, productID)
	return created, nil
}

// DeleteSource 删除当前产品子库中未被引用且非 default 的误建渠道，成功后主动失效 Redis 渠道白名单缓存。
func (u *SourceUsecase) DeleteSource(ctx context.Context, productID, sourceID int) error {
	if sourceID <= 0 {
		return model.NewError(model.ErrorNotFound, "SOURCE_NOT_FOUND", "推广渠道不存在")
	}
	target, err := u.sources.GetSourceByID(ctx, productID, sourceID)
	if err != nil {
		return err
	}
	if target.Name == model.DefaultSourceName {
		return model.NewError(model.ErrorConflict, "DEFAULT_SOURCE_PROTECTED", "默认渠道 default 受系统保护，禁止删除")
	}
	inUse, err := u.sources.HasSourceReferences(ctx, productID, sourceID)
	if err != nil {
		return err
	}
	if inUse {
		return model.NewError(model.ErrorConflict, "SOURCE_IN_USE", "该渠道已产生事件明细或日汇总数据，禁止删除")
	}
	if err := u.sources.DeleteSource(ctx, productID, sourceID); err != nil {
		return err
	}
	u.invalidateSourceCache(ctx, productID)
	return nil
}

// ListDailyStats 校验日期区间与可选整数事件类型后查询每日渠道事件 PV/UV 汇总。
func (u *SourceUsecase) ListDailyStats(ctx context.Context, productID int, filter model.SourceDailyStatFilter) ([]model.SourceDailyStat, error) {
	if filter.StartDate != "" {
		if _, err := time.Parse("2006-01-02", filter.StartDate); err != nil {
			return nil, model.NewError(model.ErrorInvalid, "INVALID_DATE", "startDate 必须为 YYYY-MM-DD 格式")
		}
	}
	if filter.EndDate != "" {
		if _, err := time.Parse("2006-01-02", filter.EndDate); err != nil {
			return nil, model.NewError(model.ErrorInvalid, "INVALID_DATE", "endDate 必须为 YYYY-MM-DD 格式")
		}
	}
	if filter.StartDate != "" && filter.EndDate != "" && filter.StartDate > filter.EndDate {
		return nil, model.NewError(model.ErrorInvalid, "INVALID_DATE", "开始日期不能晚于结束日期")
	}
	if filter.EventType != 0 && !messaging.IsValidSourceEventType(filter.EventType) {
		return nil, model.NewError(model.ErrorInvalid, "INVALID_EVENT_TYPE", "不支持的事件类型枚举值")
	}
	return u.sources.ListDailyStats(ctx, productID, filter)
}

const maxEventLogQuerySpan = 31 * 24 * time.Hour

// ListEventLogs 校验筛选条件（须传设备码或不超过 31 天的时间区间）后按游标分页查询设备事件明细日志。
func (u *SourceUsecase) ListEventLogs(ctx context.Context, productID int, filter model.SourceEventLogFilter) (model.SourceEventLogCursorPage, error) {
	if filter.EventType != 0 && !messaging.IsValidSourceEventType(filter.EventType) {
		return model.SourceEventLogCursorPage{}, model.NewError(model.ErrorInvalid, "INVALID_EVENT_TYPE", "不支持的事件类型枚举值")
	}
	if filter.Os != nil && !messaging.IsValidDeviceOs(*filter.Os) {
		return model.SourceEventLogCursorPage{}, model.NewError(model.ErrorInvalid, "INVALID_DEVICE_OS", "不支持的设备平台 os 枚举值")
	}
	if filter.StartAt != nil && filter.EndAt != nil && filter.StartAt.After(*filter.EndAt) {
		return model.SourceEventLogCursorPage{}, model.NewError(model.ErrorInvalid, "INVALID_DATE", "开始时间不能晚于结束时间")
	}
	filter.DeviceCode = strings.TrimSpace(filter.DeviceCode)
	if filter.DeviceCode == "" {
		if filter.StartAt == nil || filter.EndAt == nil || filter.EndAt.Sub(*filter.StartAt) > maxEventLogQuerySpan {
			return model.SourceEventLogCursorPage{}, model.NewError(model.ErrorInvalid, "QUERY_RANGE_TOO_LARGE", "未指定设备码时必须提供不超过 31 天的 startAt 与 endAt 时间区间")
		}
	}
	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	return u.sources.ListEventLogs(ctx, productID, filter)
}

// invalidateSourceCache 在渠道增删后主动清除该产品的 Redis 渠道白名单缓存，使 Worker 即时感知变更。
func (u *SourceUsecase) invalidateSourceCache(ctx context.Context, productID int) {
	if u.cache != nil {
		_ = u.cache.Delete(ctx, rediskeys.ProductSources(productID))
	}
}
