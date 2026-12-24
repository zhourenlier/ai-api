package model

import sharedmodel "project.com/model"

const (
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

// SourceEventTypeName 返回整数事件类型对应的英文语义名。
func SourceEventTypeName(eventType int) string {
	return sharedmodel.SourceEventTypeName(eventType)
}

// NormalizeDeviceOs 将非法设备平台枚举值归一为 DeviceOsUnknown（0）。
func NormalizeDeviceOs(osCode int) int {
	return sharedmodel.NormalizeDeviceOs(osCode)
}

// SourceEventReportInput 表示客户端上报单条推广渠道闭环事件的领域入参。
type SourceEventReportInput struct {
	Source     string
	EventType  int
	DeviceCode string
	Os         int
}

// SourceEventReportResult 表示事件受理入队后的响应结果。
type SourceEventReportResult struct {
	MessageID  string
	EventType  int
	DeviceCode string
	Accepted   bool
}
