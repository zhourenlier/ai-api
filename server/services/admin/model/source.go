package model

import (
	"time"

	sharedmodel "project.com/model"
)

const (
	// DefaultSourceName 标识每个产品子库内置且不可删除的默认推广渠道名称，复用共享 model 真相源。
	DefaultSourceName = sharedmodel.DefaultSourceName

	// SourceEventVisit 表示落地页访问事件（1）。
	SourceEventVisit = sharedmodel.SourceEventVisit
	// SourceEventDownload 表示安装包下载事件（2）。
	SourceEventDownload = sharedmodel.SourceEventDownload
	// SourceEventPreinstall 表示安装包启动事件（3）。
	SourceEventPreinstall = sharedmodel.SourceEventPreinstall
	// SourceEventInstall 表示安装成功事件（4）。
	SourceEventInstall = sharedmodel.SourceEventInstall
	// SourceEventInstallFail 表示安装失败事件（5）。
	SourceEventInstallFail = sharedmodel.SourceEventInstallFail
	// SourceEventOnline 表示客户端上线活跃事件（6）。
	SourceEventOnline = sharedmodel.SourceEventOnline
	// SourceEventLogin 表示用户登录事件（7）。
	SourceEventLogin = sharedmodel.SourceEventLogin
	// SourceEventOrder 表示创建订单事件（8）。
	SourceEventOrder = sharedmodel.SourceEventOrder
	// SourceEventBuy 表示购买支付成功事件（9）。
	SourceEventBuy = sharedmodel.SourceEventBuy
	// SourceEventUninstall 表示卸载事件（10）。
	SourceEventUninstall = sharedmodel.SourceEventUninstall

	// DeviceOsUnknown 表示未知平台（0）。
	DeviceOsUnknown = sharedmodel.DeviceOsUnknown
	// DeviceOsAndroid 表示 Android 平台（1）。
	DeviceOsAndroid = sharedmodel.DeviceOsAndroid
	// DeviceOsIOS 表示 iOS 平台（2）。
	DeviceOsIOS = sharedmodel.DeviceOsIOS
	// DeviceOsHarmony 表示 HarmonyOS 平台（3）。
	DeviceOsHarmony = sharedmodel.DeviceOsHarmony
	// DeviceOsWindows 表示 Windows 平台（4）。
	DeviceOsWindows = sharedmodel.DeviceOsWindows
	// DeviceOsMacOS 表示 macOS 平台（5）。
	DeviceOsMacOS = sharedmodel.DeviceOsMacOS
	// DeviceOsWeb 表示 Web 平台（6）。
	DeviceOsWeb = sharedmodel.DeviceOsWeb
)

// IsValidSourceEventType 校验整数事件类型是否合法（1~10）。
func IsValidSourceEventType(eventType int) bool {
	return sharedmodel.IsValidSourceEventType(eventType)
}

// IsValidDeviceOs 校验整数设备平台枚举是否合法（0~6）。
func IsValidDeviceOs(osCode int) bool {
	return sharedmodel.IsValidDeviceOs(osCode)
}

// Source 表示单个产品子库中的推广渠道领域模型。
type Source struct {
	ID        int
	Name      string
	CreatedAt time.Time
}

// SourceDailyStatFilter 描述管理端查询每日渠道事件汇总的筛选条件。
type SourceDailyStatFilter struct {
	StartDate string
	EndDate   string
	SourceID  int
	EventType int
}

// SourceDailyStat 表示按天、按渠道、按整数事件类型汇总的 PV/UV 统计项。
type SourceDailyStat struct {
	StatDate          string
	SourceID          int
	SourceName        string
	EventType         int
	TotalCount        int64
	UniqueDeviceCount int64
	UpdatedAt         time.Time
}

// SourceEventLogFilter 描述管理端按游标分页查询设备事件明细日志的筛选条件。
type SourceEventLogFilter struct {
	DeviceCode string
	SourceID   int
	EventType  int
	Os         *int
	StartAt    *time.Time
	EndAt      *time.Time
	Cursor     int
	Limit      int
}

// SourceEventLog 表示单条设备事件明细日志领域模型。
type SourceEventLog struct {
	ID         int
	SourceID   int
	SourceName string
	EventType  int
	Os         int
	DeviceCode string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// SourceEventLogCursorPage 表示设备事件明细的游标分页结果。
type SourceEventLogCursorPage struct {
	Items      []SourceEventLog
	NextCursor int
	HasMore    bool
}
