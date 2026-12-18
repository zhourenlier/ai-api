package messaging

import sharedmodel "project.com/model"

const (
	// DeviceOsUnknown 表示未知或未上报的客户端操作系统平台。
	DeviceOsUnknown = sharedmodel.DeviceOsUnknown
	// DeviceOsAndroid 表示 Android 平台。
	DeviceOsAndroid = sharedmodel.DeviceOsAndroid
	// DeviceOsIOS 表示 iOS 平台。
	DeviceOsIOS = sharedmodel.DeviceOsIOS
	// DeviceOsHarmony 表示 HarmonyOS 平台。
	DeviceOsHarmony = sharedmodel.DeviceOsHarmony
	// DeviceOsWindows 表示 Windows 平台。
	DeviceOsWindows = sharedmodel.DeviceOsWindows
	// DeviceOsMacOS 表示 macOS 平台。
	DeviceOsMacOS = sharedmodel.DeviceOsMacOS
	// DeviceOsWeb 表示 Web 浏览器平台。
	DeviceOsWeb = sharedmodel.DeviceOsWeb
)

// IsValidDeviceOs 判断整数平台枚举值是否处于合法范围（0~6）。
func IsValidDeviceOs(osCode int) bool {
	return sharedmodel.IsValidDeviceOs(osCode)
}

// NormalizeDeviceOs 将非法平台枚举值归一为 DeviceOsUnknown（0）。
func NormalizeDeviceOs(osCode int) int {
	return sharedmodel.NormalizeDeviceOs(osCode)
}

// ParseDeviceOs 解析请求头 X-Device-Os（支持大小写不敏感的名称与数字字符串），缺失或非法时回退为 0。
func ParseDeviceOs(raw string) int {
	return sharedmodel.ParseDeviceOs(raw)
}

// DeviceOsName 返回整数平台枚举对应的英文名称，非法值返回 unknown。
func DeviceOsName(osCode int) string {
	return sharedmodel.DeviceOsName(osCode)
}
