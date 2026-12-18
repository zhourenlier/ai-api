/**
 * 模块说明：推广渠道闭环 10 类整数事件枚举与客户端操作系统平台 os 枚举标签映射。
 */
import type { DeviceOsType, SourceEventType } from '@project/api-client';

export interface SourceEventOption {
  value: SourceEventType;
  label: string;
}

export interface DeviceOsOption {
  value: DeviceOsType;
  label: string;
}

/** 全部受支持的推广闭环整数事件选项（与 OpenAPI SourceEventType 严格一致）。 */
export const SOURCE_EVENT_OPTIONS: readonly SourceEventOption[] = [
  { value: 1, label: '1 - 访问' },
  { value: 2, label: '2 - 下载' },
  { value: 3, label: '3 - 安装启动' },
  { value: 4, label: '4 - 安装' },
  { value: 5, label: '5 - 安装失败' },
  { value: 6, label: '6 - 上线' },
  { value: 7, label: '7 - 登录' },
  { value: 8, label: '8 - 订单' },
  { value: 9, label: '9 - 购买' },
  { value: 10, label: '10 - 卸载' },
];

/** 全部受支持的客户端操作系统平台枚举选项（与 OpenAPI DeviceOsType 严格一致）。 */
export const DEVICE_OS_OPTIONS: readonly DeviceOsOption[] = [
  { value: 0, label: '0 - unknown' },
  { value: 1, label: '1 - Android' },
  { value: 2, label: '2 - iOS' },
  { value: 3, label: '3 - HarmonyOS' },
  { value: 4, label: '4 - Windows' },
  { value: 5, label: '5 - macOS' },
  { value: 6, label: '6 - Web' },
];

const eventLabelMap = new Map<number, string>(
  SOURCE_EVENT_OPTIONS.map((item) => [item.value, item.label]),
);

const osLabelMap = new Map<number, string>(
  DEVICE_OS_OPTIONS.map((item) => [item.value, item.label]),
);

/** 根据整数事件类型返回可读中文标签。 */
export function formatSourceEventType(eventType: number): string {
  return eventLabelMap.get(eventType) ?? `未知事件(${eventType})`;
}

/** 根据整数操作系统平台枚举返回可读标签。 */
export function formatDeviceOs(osCode: number): string {
  return osLabelMap.get(osCode) ?? `未知平台(${osCode})`;
}
