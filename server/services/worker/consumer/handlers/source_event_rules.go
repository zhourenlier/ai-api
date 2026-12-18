package handlers

import (
	"strings"
	"time"

	sharedmodel "project.com/model"
)

// DefaultSourceName 标识未知推广渠道统一归入的默认渠道名称，复用共享 model 真相源。
const DefaultSourceName = sharedmodel.DefaultSourceName

// SourceEventDayWindow 描述按配置统计时区切分后的自然日边界与 PostgreSQL DATE 日期值。
type SourceEventDayWindow struct {
	StatDate time.Time
	DayStart time.Time
	DayEnd   time.Time
}

// ComputeSourceEventDayWindow 按配置统计时区将事件时间切分为统计日期与当日半开区间 [DayStart, DayEnd)。
func ComputeSourceEventDayWindow(occurredAt time.Time, loc *time.Location) SourceEventDayWindow {
	if loc == nil {
		loc = time.FixedZone("Asia/Shanghai", 8*3600)
	}
	if occurredAt.IsZero() {
		occurredAt = time.Now()
	}
	inLoc := occurredAt.In(loc)
	dayStart := time.Date(inLoc.Year(), inLoc.Month(), inLoc.Day(), 0, 0, 0, 0, loc)
	dayEnd := dayStart.AddDate(0, 0, 1)
	statDate := time.Date(inLoc.Year(), inLoc.Month(), inLoc.Day(), 0, 0, 0, 0, time.UTC)
	return SourceEventDayWindow{
		StatDate: statDate,
		DayStart: dayStart,
		DayEnd:   dayEnd,
	}
}

// ResolveSourceIDFromMap 按渠道白名单映射解析最终渠道 ID；未命中时自动回退至 default 渠道。
func ResolveSourceIDFromMap(sourceMap map[string]int, rawName string) (int, bool) {
	cleaned := strings.TrimSpace(rawName)
	if cleaned != "" {
		if id, ok := sourceMap[cleaned]; ok && id > 0 {
			return id, true
		}
	}
	if defaultID, ok := sourceMap[DefaultSourceName]; ok && defaultID > 0 {
		return defaultID, true
	}
	return 0, false
}
