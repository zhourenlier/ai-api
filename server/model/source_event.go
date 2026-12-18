package model

import (
	"strconv"
	"strings"
)

const (
	// DefaultSourceName 标识每个产品子库内置且不可删除的默认推广渠道名称。
	DefaultSourceName = "default"

	// SourceEventVisit 表示落地页访问事件。
	SourceEventVisit = 1
	// SourceEventDownload 表示安装包下载事件。
	SourceEventDownload = 2
	// SourceEventPreinstall 表示安装包启动事件。
	SourceEventPreinstall = 3
	// SourceEventInstall 表示安装成功事件。
	SourceEventInstall = 4
	// SourceEventInstallFail 表示安装失败事件。
	SourceEventInstallFail = 5
	// SourceEventOnline 表示客户端上线活跃事件。
	SourceEventOnline = 6
	// SourceEventLogin 表示用户登录事件。
	SourceEventLogin = 7
	// SourceEventOrder 表示创建订单事件。
	SourceEventOrder = 8
	// SourceEventBuy 表示购买支付成功事件。
	SourceEventBuy = 9
	// SourceEventUninstall 表示卸载事件。
	SourceEventUninstall = 10

	// DeviceOsUnknown 表示未知或未上报的客户端操作系统平台。
	DeviceOsUnknown = 0
	// DeviceOsAndroid 表示 Android 平台。
	DeviceOsAndroid = 1
	// DeviceOsIOS 表示 iOS 平台。
	DeviceOsIOS = 2
	// DeviceOsHarmony 表示 HarmonyOS 平台。
	DeviceOsHarmony = 3
	// DeviceOsWindows 表示 Windows 平台。
	DeviceOsWindows = 4
	// DeviceOsMacOS 表示 macOS 平台。
	DeviceOsMacOS = 5
	// DeviceOsWeb 表示 Web 浏览器平台。
	DeviceOsWeb = 6
)

var sourceEventTypeNames = map[int]string{
	SourceEventVisit:       "visit",
	SourceEventDownload:    "download",
	SourceEventPreinstall:  "preinstall",
	SourceEventInstall:     "install",
	SourceEventInstallFail: "install_fail",
	SourceEventOnline:      "online",
	SourceEventLogin:       "login",
	SourceEventOrder:       "order",
	SourceEventBuy:         "buy",
	SourceEventUninstall:   "uninstall",
}

var sourceEventTypeLabels = map[int]string{
	SourceEventVisit:       "访问",
	SourceEventDownload:    "下载",
	SourceEventPreinstall:  "启动安装",
	SourceEventInstall:     "安装成功",
	SourceEventInstallFail: "安装失败",
	SourceEventOnline:      "上线活跃",
	SourceEventLogin:       "用户登录",
	SourceEventOrder:       "创建订单",
	SourceEventBuy:         "购买支付",
	SourceEventUninstall:   "卸载",
}

var deviceOsNames = map[int]string{
	DeviceOsUnknown: "unknown",
	DeviceOsAndroid: "android",
	DeviceOsIOS:     "ios",
	DeviceOsHarmony: "harmony",
	DeviceOsWindows: "windows",
	DeviceOsMacOS:   "macos",
	DeviceOsWeb:     "web",
}

var deviceOsLabels = map[int]string{
	DeviceOsUnknown: "未知",
	DeviceOsAndroid: "Android",
	DeviceOsIOS:     "iOS",
	DeviceOsHarmony: "HarmonyOS",
	DeviceOsWindows: "Windows",
	DeviceOsMacOS:   "macOS",
	DeviceOsWeb:     "Web",
}

var deviceOsNameToCode = map[string]int{
	"unknown":   DeviceOsUnknown,
	"android":   DeviceOsAndroid,
	"ios":       DeviceOsIOS,
	"harmony":   DeviceOsHarmony,
	"harmonyos": DeviceOsHarmony,
	"windows":   DeviceOsWindows,
	"win":       DeviceOsWindows,
	"macos":     DeviceOsMacOS,
	"mac":       DeviceOsMacOS,
	"web":       DeviceOsWeb,
}

// IsValidSourceEventType 校验整数事件类型是否属于受支持的 10 类推广闭环事件枚举（1~10）。
func IsValidSourceEventType(eventType int) bool {
	_, ok := sourceEventTypeNames[eventType]
	return ok
}

// SourceEventTypeName 返回整数事件类型对应的英文语义代码，非法值返回空字符串。
func SourceEventTypeName(eventType int) string {
	return sourceEventTypeNames[eventType]
}

// SourceEventTypeLabel 返回整数事件类型对应的中文展示名称，非法值返回未知事件。
func SourceEventTypeLabel(eventType int) string {
	if label, ok := sourceEventTypeLabels[eventType]; ok {
		return label
	}
	return "未知事件"
}

// IsValidDeviceOs 判断整数设备平台枚举值是否处于合法范围（0~6）。
func IsValidDeviceOs(osCode int) bool {
	_, ok := deviceOsNames[osCode]
	return ok
}

// NormalizeDeviceOs 将非法设备平台枚举值归一为 DeviceOsUnknown（0）。
func NormalizeDeviceOs(osCode int) int {
	if IsValidDeviceOs(osCode) {
		return osCode
	}
	return DeviceOsUnknown
}

// ParseDeviceOs 解析请求头 X-Device-Os（支持大小写不敏感的名称与数字字符串），缺失或非法时回退为 0。
func ParseDeviceOs(raw string) int {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	if cleaned == "" {
		return DeviceOsUnknown
	}
	if code, ok := deviceOsNameToCode[cleaned]; ok {
		return code
	}
	if num, err := strconv.Atoi(cleaned); err == nil && IsValidDeviceOs(num) {
		return num
	}
	return DeviceOsUnknown
}

// DeviceOsName 返回整数平台枚举对应的英文名称，非法值返回 unknown。
func DeviceOsName(osCode int) string {
	if name, ok := deviceOsNames[osCode]; ok {
		return name
	}
	return "unknown"
}

// DeviceOsLabel 返回整数平台枚举对应的展示名称，非法值返回未知。
func DeviceOsLabel(osCode int) string {
	if label, ok := deviceOsLabels[osCode]; ok {
		return label
	}
	return "未知"
}
